package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/RnD-Soft/retag/internal/config"
	"github.com/RnD-Soft/retag/internal/gitlab"
	"github.com/RnD-Soft/retag/internal/log"
)

// repoTagAPI — зависимости команды repo tag от GitLab API (создание и
// удаление тегов); удовлетворяется *gitlab.Client.
type repoTagAPI interface {
	CreateTag(ctx context.Context, project, tag, ref, message string) error
	DeleteTag(ctx context.Context, project, tag string) error
}

// Проверка реализации интерфейса реальным клиентом (на этапе компиляции).
var _ repoTagAPI = (*gitlab.Client)(nil)

// newRepoTagClient создаёт клиента GitLab для команды repo tag; пакетная
// переменная — подмена фейком в тестах.
var newRepoTagClient = func() (repoTagAPI, error) {
	endpoint, token, err := gitlabEnv()
	if err != nil {
		return nil, err
	}
	return gitlab.New(endpoint, token,
		gitlab.WithLogger(logger), gitlab.WithDryRun(dryrun)), nil
}

// repoTagOptions — опции команды repo tag (спека 4.1).
type repoTagOptions struct {
	project string // GitLab-проект: путь group/project или числовой ID
	tag     string // имя создаваемого тега
	ref     string // refspec источника тега: ветка, тег или SHA
	message string // сообщение тега; пустое — тег без сообщения
	force   bool   // удалить существующий тег перед созданием
}

// newRepoCmd создаёт группу repo (спека 4.1) с командой tag.
func newRepoCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "repo",
		Short: "Управление git-репозиториями (теги GitLab)",
		Long: `Управление git-репозиториями через GitLab API.

Команда tag создаёт тег в проекте GitLab (путь вида group/project либо
числовой ID).`,
	}
	cmd.AddCommand(newRepoTagCmd())
	return cmd
}

// newRepoTagCmd создаёт команду repo tag (спека 4.1). Конструктор (а не
// синглтон): env-дефолты флагов читаются на момент создания, значения
// флагов не протекают между запусками — используется и в тестах.
func newRepoTagCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tag <project> <tag>",
		Args:  cobra.ExactArgs(2),
		Short: "Создать тег в GitLab-проекте",
		Long: `Создаёт тег <tag> в GitLab-проекте <project> (путь вида group/project
либо числовой ID) от refspec --ref с опциональным сообщением.

Опция --force удаляет существующий тег перед созданием; ошибка «тег не
найден» игнорируется. Идемпотентность (спека 6.4) на эту команду не
распространяется — она простая и всегда выполняет создание тега.`,
		Example: `  retag repo tag aggredator/service v1.2.3 --ref=master --message="Release v1.2.3"
  retag repo tag aggredator/service v1.2.3 --force`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := buildRepoTagOptions(cmd, args)
			if err != nil {
				return err
			}
			client, err := newRepoTagClient()
			if err != nil {
				return err
			}
			return runRepoTag(cmd.Context(), client, opts)
		},
	}

	// Env-precedence (спека 8: флаг > env > default): дефолт флага читает
	// env, явный флаг переопределяет его.
	cmd.Flags().String("ref", config.Env("RETAG_REPO_TAG_REF", "master"),
		"refspec источника тега: ветка, тег или SHA (env RETAG_REPO_TAG_REF)")
	cmd.Flags().String("message", config.Env("RETAG_REPO_TAG_MESSAGE", ""),
		"сообщение тега (env RETAG_REPO_TAG_MESSAGE)")
	cmd.Flags().Bool("force", false,
		"удалить существующий тег перед созданием; активен при флаге true или env RETAG_REPO_TAG_FORCE=true")

	return cmd
}

// buildRepoTagOptions разбирает опции команды repo tag: позиционные
// аргументы (проект и тег) и флаги. Чистая функция — тестируется
// отдельно от RunE.
func buildRepoTagOptions(cmd *cobra.Command, args []string) (repoTagOptions, error) {
	ref, err := cmd.Flags().GetString("ref")
	if err != nil {
		return repoTagOptions{}, err
	}
	message, err := cmd.Flags().GetString("message")
	if err != nil {
		return repoTagOptions{}, err
	}
	force, err := cmd.Flags().GetBool("force")
	if err != nil {
		return repoTagOptions{}, err
	}
	// --force — precedence «флаг > env > default» (спека §8):
	// явный флаг (в том числе --force=false) перекрывает env.
	if !cmd.Flags().Changed("force") {
		force = config.EnvBool("RETAG_REPO_TAG_FORCE", false)
	}

	return repoTagOptions{
		project: args[0],
		tag:     args[1],
		ref:     ref,
		message: message,
		force:   force,
	}, nil
}

// runRepoTag выполняет команду repo tag (спека 4.1): при --force тег
// сначала удаляется (клиент 404-толерантен сам), затем создаётся от
// указанного ref. Лог — блок ">>> Repo" со строками From/To и
// результатом операции.
func runRepoTag(ctx context.Context, client repoTagAPI, opts repoTagOptions) error {
	logger.Infof(">>> Repo %s", opts.project)
	logger.Shift(2)
	defer logger.Unshift(2)

	if opts.force {
		logger.Infof("Deleting tag %s...", logger.Yellow(opts.tag))
		if err := client.DeleteTag(ctx, opts.project, opts.tag); err != nil {
			return fmt.Errorf("удаление тега %s: %w", opts.tag, err)
		}
		logger.Infof("Deleted tag %s", logger.Yellow(opts.tag))
	}

	repoFromTo(logger, "From", opts.ref, opts.project+"@"+opts.ref)

	if err := client.CreateTag(ctx, opts.project, opts.tag, opts.ref, opts.message); err != nil {
		return fmt.Errorf("создание тега %s: %w", opts.tag, err)
	}

	repoFromTo(logger, "To", opts.tag, opts.project+"@"+opts.tag)
	logger.Infof("тег создан")
	return nil
}

// repoFromTo печатает строку "From/To [tag]: value" git-блока (спека
// 4.1; формат как в release-пакете, спека 6.5): метка — ширина 5,
// после "[tag]:" — два пробела; тег — жёлтый.
func repoFromTo(lg *log.Logger, label, tag, value string) {
	lg.Infof("%-5s%s:  %s", label, "["+lg.Yellow(tag)+"]", value)
}

func init() {
	rootCmd.AddCommand(newRepoCmd())
}
