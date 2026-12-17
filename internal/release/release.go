// Package release — сценарий выпуска релиза по манифесту (спека,
// docs/FUNCTIONAL.md, разделы 6.4–6.6): определение ревизий сервисов,
// ретеггирование образов (с продвижением в целевой проект Harbor),
// идемпотентная расстановка git-тегов и выгрузка Markdown-манифеста
// релиза.
//
// Внешние зависимости (GitLab, реестр) внедряются интерфейсами — пакет
// не зависит от конкретных клиентов и в тестах заменяется фейками.
package release

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/RnD-Soft/retag/internal/gitlab"
	"github.com/RnD-Soft/retag/internal/log"
	"github.com/RnD-Soft/retag/internal/manifest"
	"github.com/RnD-Soft/retag/internal/registry"
)

// msk — часовая зона MSK (UTC+3): время в сообщении git-тега и логах —
// московское.
var msk = time.FixedZone("MSK", 3*3600)

// Now — текущее время в зоне MSK; пакетная переменная для подмены
// фиксированным значением в тестах.
var Now = func() time.Time { return time.Now().In(msk) }

// GitLabAPI — зависимости сценария от GitLab API (ревизии, теги);
// удовлетворяется *gitlab.Client.
type GitLabAPI interface {
	Revision(ctx context.Context, project, ref string) (string, error)
	GetTag(ctx context.Context, project, tag string) (*gitlab.Tag, error)
	CreateTag(ctx context.Context, project, tag, ref, message string) error
}

// RegistryAPI — зависимости сценария от реестра образов (ретеггирование,
// promotion); удовлетворяется *registry.Client.
type RegistryAPI interface {
	Retag(ctx context.Context, img registry.Image, newTag, newProject string) (registry.Image, error)
}

// Options — параметры команды release.
type Options struct {
	Config   string // путь к манифесту релиза (обязателен)
	Name     string // имя релиза; пусто → поле Release манифеста
	Project  string // целевой проект Harbor (promotion); пусто — без promotion
	Manifest string // путь выходного Markdown-файла (обязателен)
	Branches map[string]string
}

// Run выполняет сценарий релиза (спека 6.5): манифест читается и
// валидируется, имя релиза — opts.Name или поле release; для каждого
// сервиса определяется ревизия ветки, образы ретеггируются в имя релиза
// (тег исходного образа — ревизия + суффикс), git-тег ставится
// идемпотентно (спека 6.4), итог выгружается в Markdown-манифест
// (спека 6.6).
func Run(ctx context.Context, gl GitLabAPI, reg RegistryAPI, lg *log.Logger, opts Options) error {
	m, err := manifest.Load(opts.Config)
	if err != nil {
		return err
	}
	if err := m.ApplyBranchOverrides(opts.Branches); err != nil {
		return fmt.Errorf("манифест %s: %w", opts.Config, err)
	}

	name := opts.Name
	if name == "" {
		name = m.Release
	}
	tagMessage := "Release " + name + " at " + Now().Format(time.RFC3339)

	lg.Infof("*** Starting '%s'...", lg.Cyan(lg.Bold(tagMessage)))

	r := &runner{
		gl:         gl,
		reg:        reg,
		lg:         lg,
		opts:       opts,
		m:          m,
		name:       name,
		tagMessage: tagMessage,
	}
	r.markdown.WriteString("## Services\n\n")

	for _, svc := range m.Services {
		if err := r.service(ctx, svc); err != nil {
			return err
		}
	}

	// Markdown-манифест: блок без хвостового перевода строки (спека 6.6).
	if err := os.WriteFile(opts.Manifest, []byte(strings.TrimSpace(r.markdown.String())), 0o644); err != nil {
		return fmt.Errorf("манифест релиза %s: %w", opts.Manifest, err)
	}

	lg.Infof("*** Completed '%s'", lg.Cyan(lg.Bold(tagMessage)))
	return nil
}

// runner — состояние одного запуска сценария релиза.
type runner struct {
	gl         GitLabAPI
	reg        RegistryAPI
	lg         *log.Logger
	opts       Options
	m          *manifest.Manifest
	name       string // имя релиза: opts.Name или поле release
	tagMessage string // сообщение git-тега
	markdown   strings.Builder
}

// service выпускает один сервис (спека 6.5, шаг 4): определяет проект,
// ветку и ревизию, ретеггирует образы и ставит git-тег.
func (r *runner) service(ctx context.Context, svc manifest.Service) error {
	project, err := manifest.ProjectName(svc.Repo)
	if err != nil {
		return fmt.Errorf("service %s: %w", svc.Name, err)
	}

	// Кандидаты ветки (спека 6.3): явная ветка сервиса перекрывает
	// список целиком (одиночный кандидат — перебор вырожден); иначе —
	// default-branch по порядку, приоритет — позицией.
	candidates := manifest.BranchList{svc.Branch}
	if svc.Branch == "" {
		candidates = r.m.DefaultBranches
	}
	if len(candidates) == 0 {
		return fmt.Errorf("service %s: ветка не задана (branch или default-branch)", svc.Name)
	}

	var branch, revision string
	for i, candidate := range candidates {
		rev, err := r.gl.Revision(ctx, project, candidate)
		if err == nil {
			branch, revision = candidate, rev
			break
		}
		var rnf *gitlab.RevisionNotFoundError
		if !errors.As(err, &rnf) || rnf.ProjectMissing || i == len(candidates)-1 {
			// Не «ref не найден» (сеть, 5xx, отмена) — перебор бессмыслен;
			// не найден проект — остальные кандидаты того же проекта тоже
			// не существуют; последний кандидат — ошибка как раньше.
			return fmt.Errorf("service %s: %w", svc.Name, err)
		}
		r.lg.Warnf("There is no '%s' revision at %s, trying '%s'",
			candidate, project, candidates[i+1])
	}

	// Строка тега сервиса (спека 6.5): "<имя>, <ревизия>@<ветка>:".
	r.lg.Infof("%s, %s@%s:", r.lg.Yellow(svc.Name), r.lg.Bold(revision), branch)
	r.lg.Shift(2)
	defer r.lg.Unshift(2)

	// Заголовок блока сервиса.
	r.lg.Infof("%s", r.lg.Green(fmt.Sprintf("==> Releasing service %s from %s at %s:",
		r.lg.Bold(svc.Name), svc.Repo, r.lg.Bold(branch))))
	r.lg.Shift(2)
	defer r.lg.Unshift(2)

	for _, imageName := range svc.Images {
		if err := r.image(ctx, svc, imageName, revision); err != nil {
			return err
		}
	}

	// Git-тег ставится один раз на сервис, после цикла по образам
	// (спека 6.5, шаг 4.4; идемпотентность — спека 6.4).
	return r.gitTag(ctx, project, svc, revision, branch)
}

// image ретеггирует один образ сервиса (спека 6.5, шаги 4.2–4.3 и 4.5):
// тег исходного образа — ревизия (+ суффикс), новый тег — имя релиза,
// при заданном opts.Project — продвижение в целевой проект.
func (r *runner) image(ctx context.Context, svc manifest.Service, imageName, revision string) error {
	img, err := registry.ParseImage(imageName)
	if err != nil {
		return fmt.Errorf("service %s: %w", svc.Name, err)
	}

	// Тег образа из манифеста игнорируется (в манифесте образы без тега,
	// спека 5): тег — ревизия, суффикс сервиса перекрывает default-суффикс.
	suffix := svc.Suffix
	if suffix == "" {
		suffix = r.m.DefaultSuffix
	}
	img.Tag = revision
	if suffix != "" {
		img.Tag += "-" + suffix
	}

	r.lg.Infof(">>> Image %s/%s", img.Host, img.Repo)
	r.lg.Shift(2)
	defer r.lg.Unshift(2)

	fromTo(r.lg, "From", img.Tag, img.Full())
	newImg, err := r.reg.Retag(ctx, img, r.name, r.opts.Project)
	if err != nil {
		return fmt.Errorf("service %s: %w", svc.Name, err)
	}
	fromTo(r.lg, "To", newImg.Tag, newImg.Full())

	// Строка Markdown-манифеста (спека 6.6): версия — исходный тег,
	// образ — итоговое полное имя.
	r.markdown.WriteString("* **Name**: `" + svc.Name + "`<br>**Version**: " +
		img.Tag + "<br>**Image**: " + newImg.Full() + "\n")
	return nil
}

// gitTag ставит git-тег релиза на ревизию ветки сервиса — идемпотентно
// (спека 6.4): существующий тег на той же ревизии не пересоздаётся
// (повторный запуск релиза безопасен); тег на другой ревизии —
// перезапись не выполняется, ошибку возвращает GitLab при создании.
func (r *runner) gitTag(ctx context.Context, project string, svc manifest.Service, revision, branch string) error {
	r.lg.Infof(">>> Repo %s", svc.Repo)
	r.lg.Shift(2)
	defer r.lg.Unshift(2)

	// Спека 6.5: "<repo>~<ревизия>@<ref>" — для From это ветка,
	// для To — имя релиза.
	repoFromTo(r.lg, "From", revision, fmt.Sprintf("%s~%s@%s", svc.Repo, revision, branch))

	t, err := r.gl.GetTag(ctx, project, r.name)
	if err != nil {
		return fmt.Errorf("service %s: %w", svc.Name, err)
	}
	if t != nil && strings.HasPrefix(t.CommitID, revision) {
		// Тег уже указывает на ту же ревизию — повторное создание
		// не выполняем (спека 6.4).
		repoFromTo(r.lg, "To", r.name,
			fmt.Sprintf("%s~%s@%s (already tagged)", svc.Repo, revision, r.name))
		return nil
	}

	if err := r.gl.CreateTag(ctx, project, r.name, revision, r.tagMessage); err != nil {
		return fmt.Errorf("service %s: %w", svc.Name, err)
	}
	repoFromTo(r.lg, "To", r.name, fmt.Sprintf("%s~%s@%s", svc.Repo, revision, r.name))
	return nil
}

// fromTo печатает строку "From/To [tag]: value" блока образа (спека 6.5):
// метка дополняется до 5 символов, поле "[tag]:" — до 15 плюс пробел,
// значения From и To выравниваются по одной колонке; тег — жёлтый.
func fromTo(lg *log.Logger, label, tag, value string) {
	lg.Infof("%-5s%s %s", label, lg.Yellow(fmt.Sprintf("%-15s", "["+tag+"]:")), value)
}

// repoFromTo печатает строку "From/To [tag]: value" git-блока (спека 6.5):
// метка — ширина 5, после "[tag]:" — два пробела; тег — жёлтый.
func repoFromTo(lg *log.Logger, label, tag, value string) {
	lg.Infof("%-5s%s:  %s", label, "["+lg.Yellow(tag)+"]", value)
}
