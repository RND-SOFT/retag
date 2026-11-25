// Package cli определяет команды утилиты retag (спека: docs/FUNCTIONAL.md, раздел 3–5).
package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/RnD-Soft/retag/internal/version"
)

// verbose — глобальная опция --verbose: debug-уровень логирования.
var verbose bool

var rootCmd = &cobra.Command{
	Use:   "retag",
	Short: "Управление тегами в GitLab и Docker Registry (Harbor)",
	Long: `Retag — CLI-утилита для автоматизации тегирования и релизного процесса
в связке GitLab + Docker Registry (Harbor).

Возможности:
  retag docker tag   — ретеггирование образа без скачивания (+ promotion);
  retag repo tag     — создание тега в GitLab-проекте;
  retag release      — выпуск релиза набора сервисов по манифесту release.yml.

Авторизация:
  GITLAB_API_ENDPOINT       — базовый URL GitLab API (напр. https://br.rnds.pro/api/v4)
  GITLAB_API_PRIVATE_TOKEN  — приватный токен GitLab
  DOCKER_AUTH_CONFIG        — docker-конфиг с auths (или ~/.docker/config.json)`,
	// Cobra сам добавляет флаг --version (и -v) при непустом Version.
	Version: version.GetVersion(),
	// Ошибки выполнения не должны сопровождаться печатью всего help.
	SilenceUsage: true,
}

var versionCmd = &cobra.Command{
	Use:     "version",
	Aliases: []string{"v"},
	Short:   "Показать версию и метаданные сборки",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Fprintf(cmd.OutOrStdout(), "retag %s\n", version.GetVersion())
		fmt.Fprintf(cmd.OutOrStdout(), "  commit:     %s\n", version.GetGitCommit())
		fmt.Fprintf(cmd.OutOrStdout(), "  built at:   %s\n", version.GetBuildTime())
		fmt.Fprintf(cmd.OutOrStdout(), "  go version: %s\n", version.GetGoVersion())
		return nil
	},
}

func init() {
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false,
		"подробный вывод (debug-уровень логирования)")

	rootCmd.AddCommand(versionCmd)
}

// Execute запускает CLI.
func Execute() error {
	return rootCmd.Execute()
}
