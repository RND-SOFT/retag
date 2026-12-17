package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/RnD-Soft/retag/internal/config"
	"github.com/RnD-Soft/retag/internal/release"
)

// releaseOptions — опции команды release (спека 4.3).
type releaseOptions struct {
	config   string // путь к манифесту релиза release.yml
	name     string // имя релиза; пусто → поле release манифеста
	project  string // целевой проект Harbor (promotion); пусто — без promotion
	api      string // тип API реестра
	manifest string // путь выходного Markdown-манифеста релиза
	branches map[string]string
}

// newReleaseCmd создаёт команду release (спека 4.3). Конструктор (а не
// синглтон): env-дефолты флагов читаются на момент создания, значения
// флагов не протекают между запусками — используется и в тестах.
func newReleaseCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "release",
		Args:  cobra.NoArgs,
		Short: "Выпустить релиз набора сервисов по манифесту",
		Long: `Выпуск релиза набора сервисов по манифесту release.yml (см.
docs/FUNCTIONAL.md, разделы 5–6): определение ревизий сервисов,
ретеггирование образов в имя релиза, идемпотентная расстановка git-тегов
и выгрузка Markdown-манифеста релиза.`,
		Example: `  retag release --name=v2026.11 --project=aggrelease
  retag release --config=./release.yml --manifest=./out/manifest.md`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts, err := buildReleaseOptions(cmd)
			if err != nil {
				return err
			}
			gl, err := newGitLabClient()
			if err != nil {
				return err
			}
			reg := newRegistryClient(opts.api)
			return release.Run(cmd.Context(), gl, reg, logger, release.Options{
				Config:   opts.config,
				Name:     opts.name,
				Project:  opts.project,
				Manifest: opts.manifest,
				Branches: opts.branches,
			})
		},
	}

	// Env-precedence (спека 8: флаг > env > default): дефолт флага читает
	// env, явный флаг переопределяет его.
	cmd.Flags().String("config", config.Env("RETAG_RELEASE_CONFIG", "./release.yml"),
		"путь к манифесту релиза (env RETAG_RELEASE_CONFIG)")
	cmd.Flags().String("name", config.Env("RETAG_RELEASE_NAME", ""),
		"имя релиза; переопределяет поле release манифеста (env RETAG_RELEASE_NAME)")
	cmd.Flags().String("project", config.Env("RETAG_RELEASE_PROJECT", ""),
		"целевой проект Harbor для promotion всех образов (env RETAG_RELEASE_PROJECT)")
	cmd.Flags().String("api", config.Env("RETAG_RELEASE_API", "harbor"),
		"тип API реестра; реализован только harbor (env RETAG_RELEASE_API)")
	cmd.Flags().String("manifest", config.Env("RETAG_RELEASE_MANIFEST", "./manifest.md"),
		"файл выгрузки Markdown-манифеста релиза (env RETAG_RELEASE_MANIFEST)")
	cmd.Flags().StringArray("branch", branchFlagDefaults(),
		"переопределение ветки сервиса: <сервис>=<ref>, повторяем (env RETAG_RELEASE_BRANCH — пары через запятую)")

	return cmd
}

func branchFlagDefaults() []string {
	v := config.Env("RETAG_RELEASE_BRANCH", "")
	if v == "" {
		return nil
	}
	return strings.Split(v, ",")
}

func parseBranchPairs(values []string) (map[string]string, error) {
	pairs := make(map[string]string, len(values))
	for _, v := range values {
		name, ref, ok := strings.Cut(v, "=")
		if !ok {
			return nil, fmt.Errorf("ветка сервиса: ожидается формат <сервис>=<ref>, получено %q", v)
		}
		name, ref = strings.TrimSpace(name), strings.TrimSpace(ref)
		if name == "" {
			return nil, fmt.Errorf("ветка сервиса: пустое имя сервиса в %q", v)
		}
		if ref == "" {
			return nil, fmt.Errorf("ветка сервиса: пустой ref для сервиса %s", name)
		}
		if _, dup := pairs[name]; dup {
			return nil, fmt.Errorf("ветка сервиса: сервис %s указан более одного раза", name)
		}
		pairs[name] = ref
	}
	return pairs, nil
}

// buildReleaseOptions разбирает опции команды release. Чистая функция —
// тестируется отдельно от RunE.
func buildReleaseOptions(cmd *cobra.Command) (releaseOptions, error) {
	flags := cmd.Flags()
	opts := releaseOptions{}

	var err error
	if opts.config, err = flags.GetString("config"); err != nil {
		return releaseOptions{}, err
	}
	if opts.name, err = flags.GetString("name"); err != nil {
		return releaseOptions{}, err
	}
	if opts.project, err = flags.GetString("project"); err != nil {
		return releaseOptions{}, err
	}
	if opts.api, err = flags.GetString("api"); err != nil {
		return releaseOptions{}, err
	}
	if opts.manifest, err = flags.GetString("manifest"); err != nil {
		return releaseOptions{}, err
	}
	values, err := flags.GetStringArray("branch")
	if err != nil {
		return releaseOptions{}, err
	}
	if opts.branches, err = parseBranchPairs(values); err != nil {
		return releaseOptions{}, err
	}
	return opts, nil
}

func init() {
	rootCmd.AddCommand(newReleaseCmd())
}
