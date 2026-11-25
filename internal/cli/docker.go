package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/RnD-Soft/retag/internal/config"
	"github.com/RnD-Soft/retag/internal/log"
	"github.com/RnD-Soft/retag/internal/registry"
	"github.com/RnD-Soft/retag/internal/release"
)

// dockerTagOptions — опции команды docker tag (спека 4.2).
type dockerTagOptions struct {
	image   string         // исходный образ, как задан опцией/--env
	img     registry.Image // разобранный образ; суффикс применён к тегу
	newTag  string         // новый тег
	project string         // целевой проект Harbor (promotion); пусто — без promotion
	api     string         // тип API реестра
	suffix  string         // суффикс, добавленный к исходному тегу
}

// newDockerCmd создаёт группу docker (спека 4.2) с командой tag.
func newDockerCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "docker",
		Short: "Управление docker-образами (реестр)",
		Long: `Управление docker-образами через Docker Registry HTTP API V2 и Harbor API.

Команда tag ретеггирует образ без скачивания (перепубликация манифеста)
с опциональным продвижением в другой проект Harbor.`,
	}
	cmd.AddCommand(newDockerTagCmd())
	return cmd
}

// newDockerTagCmd создаёт команду docker tag (спека 4.2). Конструктор
// (а не синглтон): env-дефолты флагов читаются на момент создания,
// значения флагов не протекают между запусками — используется и в тестах.
func newDockerTagCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tag",
		Args:  cobra.NoArgs,
		Short: "Ретеггировать образ без скачивания (+ promotion)",
		Long: `Ретеггирование образа без скачивания: манифест образа перепубликуется
в реестре под новым тегом (docker pull / docker push не выполняются,
слои не перекачиваются — трафик равен размеру манифеста).

Promotion: при заданном --project артефакт копируется в целевой проект
Harbor; имя целевого репозитория — путь репозитория, в котором '/'
заменены на '-'.

Суффикс --suffix добавляется к ИСХОДНОМУ тегу ДО ретеггирования:
<image>:<tag>-<suffix> ретеггируется в <tag-новый>.`,
		Example: `  # ретеггирование образа (эквивалент docker tag):
  retag docker tag --image=harbor.rnds.pro/aggredator/admin:1f86c981-qa --tag=v1.2.3

  # суффикс добавляется к исходному тегу:
  retag docker tag --image=registry/image:0a4bfc5 --tag=v1.2.3 --suffix stable
  # эквивалентно: docker tag registry/image:0a4bfc5-stable registry/image:v1.2.3

  # ретеггирование + продвижение в проект aggrelease:
  retag docker tag --image=harbor.rnds.pro/aggredator/consul:1.20.1 --tag=1.20.1 --project=aggrelease
  # результат: harbor.rnds.pro/aggrelease/aggredator-consul:1.20.1`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := buildDockerTagOptions(cmd)
			if err != nil {
				return err
			}
			client := newRegistryClient(opts.api)
			return runDockerTag(cmd.Context(), client, opts)
		},
	}

	// Env-precedence (спека 8: флаг > env > default): дефолт флага читает
	// env, явный флаг переопределяет его. --image и --tag обязательны
	// (флаг или env), проверка — в buildDockerTagOptions.
	cmd.Flags().String("image", config.Env("RETAG_DOCKER_TAG_IMAGE", ""),
		"полный образ (тег опционален, тогда latest); обязательна (env RETAG_DOCKER_TAG_IMAGE)")
	cmd.Flags().String("tag", config.Env("RETAG_DOCKER_TAG_TAG", ""),
		"новый тег; обязательна (env RETAG_DOCKER_TAG_TAG)")
	cmd.Flags().String("project", config.Env("RETAG_DOCKER_TAG_PROJECT", ""),
		"целевой проект Harbor: promotion образа (env RETAG_DOCKER_TAG_PROJECT)")
	cmd.Flags().String("api", config.Env("RETAG_DOCKER_TAG_API", "harbor"),
		"тип API реестра; реализован только harbor (env RETAG_DOCKER_TAG_API)")
	cmd.Flags().String("suffix", config.Env("RETAG_DOCKER_TAG_SUFFIX", ""),
		"суффикс, добавляемый к исходному тегу: <tag>-<suffix> (env RETAG_DOCKER_TAG_SUFFIX)")

	return cmd
}

// buildDockerTagOptions разбирает опции команды docker tag: обязательные
// --image/--tag (флаг или env), суффикс применяется к исходному тегу
// ДО ретеггирования (спека 4.2). Чистая функция — тестируется отдельно
// от RunE.
func buildDockerTagOptions(cmd *cobra.Command) (dockerTagOptions, error) {
	flags := cmd.Flags()

	image, err := flags.GetString("image")
	if err != nil {
		return dockerTagOptions{}, err
	}
	// Обязательная опция: пустое итоговое значение (флаг не задан явно
	// и env пуст) — понятная ошибка.
	if image == "" {
		return dockerTagOptions{}, fmt.Errorf("обязательна опция --image или переменная RETAG_DOCKER_TAG_IMAGE")
	}

	newTag, err := flags.GetString("tag")
	if err != nil {
		return dockerTagOptions{}, err
	}
	if newTag == "" {
		return dockerTagOptions{}, fmt.Errorf("обязательна опция --tag или переменная RETAG_DOCKER_TAG_TAG")
	}

	project, err := flags.GetString("project")
	if err != nil {
		return dockerTagOptions{}, err
	}
	api, err := flags.GetString("api")
	if err != nil {
		return dockerTagOptions{}, err
	}
	suffix, err := flags.GetString("suffix")
	if err != nil {
		return dockerTagOptions{}, err
	}

	img, err := registry.ParseImage(image)
	if err != nil {
		return dockerTagOptions{}, err
	}
	// Суффикс добавляется к ИСХОДНОМУ тегу до ретеггирования (спека 4.2):
	// harbor.pro/g/admin:0a4bfc5 + stable → 0a4bfc5-stable.
	if suffix != "" {
		img.Tag = img.Tag + "-" + suffix
	}

	return dockerTagOptions{
		image:   image,
		img:     img,
		newTag:  newTag,
		project: project,
		api:     api,
		suffix:  suffix,
	}, nil
}

// runDockerTag выполняет команду docker tag (спека 4.2): ретеггирование
// образа без скачивания и (при заданном проекте) promotion. Лог — блок
// ">>> Image" со строками From/To (спека 9: теги — жёлтые, значения
// выровнены по одной колонке).
func runDockerTag(ctx context.Context, client release.RegistryAPI, opts dockerTagOptions) error {
	logger.Infof(">>> Image %s/%s", opts.img.Host, opts.img.Repo)
	logger.Shift(2)
	defer logger.Unshift(2)

	imageFromTo(logger, "From", opts.img.Tag, opts.img.Full())

	newImg, err := client.Retag(ctx, opts.img, opts.newTag, opts.project)
	if err != nil {
		return fmt.Errorf("ретеггирование %s: %w", opts.img.Full(), err)
	}

	imageFromTo(logger, "To", newImg.Tag, newImg.Full())
	return nil
}

// imageFromTo печатает строку "From/To [tag]: value" блока образа
// (спека 4.2; формат как в release-пакете, спека 6.5): метка — ширина 5,
// поле "[tag]:" — до 15 символов плюс пробел, значения From и To
// выравниваются по одной колонке; тег — жёлтый.
func imageFromTo(lg *log.Logger, label, tag, value string) {
	lg.Infof("%-5s%s %s", label, lg.Yellow(fmt.Sprintf("%-15s", "["+tag+"]:")), value)
}

func init() {
	rootCmd.AddCommand(newDockerCmd())
}
