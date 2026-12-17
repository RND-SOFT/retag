// Package cli определяет команды утилиты retag (спека: docs/FUNCTIONAL.md, разделы 3–5).
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/RnD-Soft/retag/internal/gitlab"
	"github.com/RnD-Soft/retag/internal/log"
	"github.com/RnD-Soft/retag/internal/registry"
	"github.com/RnD-Soft/retag/internal/release"
	"github.com/RnD-Soft/retag/internal/version"
)

// verbose — глобальная опция --verbose: debug-уровень логирования (спека 3).
var verbose bool

// dryrun — глобальная опция --dryrun: пробный запуск (спека 3) —
// изменяющие HTTP-запросы (не-GET) печатаются, но не выполняются.
var dryrun bool

// logger — логгер команд пакета (спека 9). Создаётся в PersistentPreRun
// корневой команды перед RunE любой подкоманды (подкоманды пакета его
// не переопределяют, поэтому выполняется всегда). Пакетная переменная:
// команды пишут в неё, тесты подменяют приёмник вывода через logOut.
var logger *log.Logger

// logOut — приёмник вывода логгера (спека 9: STDOUT); пакетная
// переменная — в тестах подменяется буфером.
var logOut io.Writer = os.Stdout

// rootCmd — корневая команда (production-экземпляр). Собирается
// конструктором newRootCmd: тесты строят через него же свежие деревья
// команд — env-дефолты флагов читаются на момент создания конструктора,
// а значения флагов не протекают между запусками.
var rootCmd = newRootCmd()

// newRootCmd создаёт корневую команду утилиты.
func newRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "retag",
		Short: "Управление тегами в GitLab и Docker Registry (Harbor)",
		Long: `Retag — CLI-утилита для автоматизации тегирования и релизного процесса
в связке GitLab + Docker Registry (Harbor).

Возможности:
  retag docker tag   — ретеггирование образа без скачивания (+ promotion);
  retag repo tag     — создание тега в GitLab-проекте;
  retag release      — выпуск релиза набора сервисов по манифесту release.yml.

Авторизация:
  GITLAB_API_ENDPOINT       — базовый URL GitLab API (напр. https://br.rnds.pro/api/v4);
                              если не задан — CI_API_V4_URL (GitLab CI)
  GITLAB_API_PRIVATE_TOKEN  — приватный токен GitLab
  DOCKER_AUTH_CONFIG        — docker-конфиг с auths (или ~/.docker/config.json)`,
		// Cobra сам добавляет флаг --version (и -v) при непустом Version;
		// формат вывода задаётся шаблоном по гайду VERSIONING §7.
		Version: version.GetVersion(),
		// Автогенерируемая cobra-команда completion не поставляется
		// утилитой — отключена (спека 3: только перечисленные команды).
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		// Ошибки выполнения не должны сопровождаться печатью всего help.
		SilenceUsage: true,
		// Логгер обязан существовать к моменту RunE любой подкоманды:
		// cobra вызывает PersistentPreRun ближайшей команды, где он
		// определён, — подкоманды пакета его не переопределяют.
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			logger = log.New(logOut, verbose)
			// Баннер пробного режима (спека 3): последующие строки
			// сценария (From/To, «тег создан», *** Completed) описывают
			// план, а не выполненные операции.
			if dryrun {
				logger.Infof("*** DRY-RUN: %s",
					logger.Cyan(logger.Bold("пробный запуск — изменяющие операции не выполняются")))
			}
		},
	}

	cmd.SetVersionTemplate(version.Line("retag") + "\n")

	cmd.PersistentFlags().BoolVar(&verbose, "verbose", false,
		"подробный вывод (debug-уровень логирования)")

	cmd.PersistentFlags().BoolVar(&dryrun, "dryrun", false,
		"пробный запуск: изменяющие HTTP-запросы (PUT/POST/DELETE) печатаются, но не выполняются; GET выполняются")

	cmd.AddCommand(versionCmd)

	return cmd
}

var versionCmd = &cobra.Command{
	Use:     "version",
	Aliases: []string{"v"},
	Short:   "Показать версию и метаданные сборки",
	RunE: func(cmd *cobra.Command, args []string) error {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), version.Line("retag"))
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "  go version: %s\n", version.GetGoVersion())
		return err
	},
}

// gitlabEnv читает параметры GitLab API из переменных окружения (спека
// 7.1); endpoint: GITLAB_API_ENDPOINT, при отсутствии — CI_API_V4_URL
// (fallback как в ruby-gitlab); отсутствующая переменная — понятная
// ошибка с её именем.
func gitlabEnv() (endpoint, token string, err error) {
	endpoint = os.Getenv("GITLAB_API_ENDPOINT")
	if endpoint == "" {
		endpoint = os.Getenv("CI_API_V4_URL")
	}
	if endpoint == "" {
		return "", "", errors.New("GITLAB_API_ENDPOINT или CI_API_V4_URL не задан")
	}
	token = os.Getenv("GITLAB_API_PRIVATE_TOKEN")
	if token == "" {
		return "", "", errors.New("GITLAB_API_PRIVATE_TOKEN не задан")
	}
	return endpoint, token, nil
}

// newGitLabClient создаёт клиента GitLab для команды release (спека
// 4.3); пакетная переменная — подмена фейком в тестах.
var newGitLabClient = func() (release.GitLabAPI, error) {
	endpoint, token, err := gitlabEnv()
	if err != nil {
		return nil, err
	}
	return gitlab.New(endpoint, token,
		gitlab.WithLogger(logger), gitlab.WithDryRun(dryrun)), nil
}

// newRegistryClient создаёт клиента реестра образов для команд docker
// tag и release (спека 4.2–4.3); пакетная переменная — подмена фейком
// в тестах.
var newRegistryClient = func(api string) release.RegistryAPI {
	return registry.New(api, registry.WithLogger(logger), registry.WithDryRun(dryrun))
}

// Проверка реализации интерфейсов реальными клиентами (на этапе компиляции).
var (
	_ release.GitLabAPI   = (*gitlab.Client)(nil)
	_ release.RegistryAPI = (*registry.Client)(nil)
)

// Execute запускает CLI.
func Execute() error {
	return rootCmd.Execute()
}
