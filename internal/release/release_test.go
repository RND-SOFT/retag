package release

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/RnD-Soft/retag/internal/gitlab"
	"github.com/RnD-Soft/retag/internal/log"
	"github.com/RnD-Soft/retag/internal/registry"
)

// Проверка реализации интерфейсов фейками — на этапе компиляции.
var (
	_ GitLabAPI   = (*fakeGitLab)(nil)
	_ RegistryAPI = (*fakeRegistry)(nil)
)

// fakeGitLab — фейк GitLabAPI: возвращает преднастроенные ревизии и тег,
// записывает вызовы Revision и CreateTag.
type fakeGitLab struct {
	revisions map[string]string // project → ревизия (ref не различается)
	refErrs   map[string]error  // ref → ошибка Revision (проверяется первым)
	revErr    error             // ошибка Revision (приоритетнее ревизий)
	tag       *gitlab.Tag       // тег, возвращаемый GetTag; nil — тега нет
	createErr error             // ошибка CreateTag (вызов записывается)
	revCalls  []revCall         // журнал вызовов Revision
	created   []createCall      // журнал вызовов CreateTag
}

// revCall — зафиксированный вызов Revision.
type revCall struct {
	project string
	ref     string
}

// createCall — зафиксированный вызов CreateTag.
type createCall struct {
	project string
	tag     string
	ref     string
	message string
}

func (f *fakeGitLab) Revision(ctx context.Context, project, ref string) (string, error) {
	f.revCalls = append(f.revCalls, revCall{project: project, ref: ref})
	if err, ok := f.refErrs[ref]; ok {
		return "", err
	}
	if f.revErr != nil {
		return "", f.revErr
	}
	if rev, ok := f.revisions[project]; ok {
		return rev, nil
	}
	return "", fmt.Errorf("нет ревизии для проекта %q", project)
}

func (f *fakeGitLab) GetTag(ctx context.Context, project, tag string) (*gitlab.Tag, error) {
	return f.tag, nil
}

func (f *fakeGitLab) CreateTag(ctx context.Context, project, tag, ref, message string) error {
	f.created = append(f.created, createCall{project: project, tag: tag, ref: ref, message: message})
	if f.createErr != nil {
		return f.createErr
	}
	return nil
}

// fakeRegistry — фейк RegistryAPI: записывает вызовы Retag и возвращает
// образ с новым тегом; при заданном проекте путь репозитория
// переписывается по правилу promotion (спека 6.2: '/' → '-').
type fakeRegistry struct {
	calls []retagCall
	err   error
}

// retagCall — зафиксированный вызов Retag.
type retagCall struct {
	image      registry.Image
	newTag     string
	newProject string
}

func (f *fakeRegistry) Retag(ctx context.Context, img registry.Image, newTag, newProject string) (registry.Image, error) {
	f.calls = append(f.calls, retagCall{image: img, newTag: newTag, newProject: newProject})
	if f.err != nil {
		return registry.Image{}, f.err
	}
	repo := img.Repo
	if newProject != "" {
		repo = newProject + "/" + strings.ReplaceAll(img.Repo, "/", "-")
	}
	return registry.Image{Host: img.Host, Repo: repo, Tag: newTag}, nil
}

// writeConfig записывает манифест релиза и возвращает путь к нему.
func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "release.yml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("запись манифеста: %v", err)
	}
	return path
}

// stubNow фиксирует Now (фиксированное время в MSK) для
// детерминированных golden-тестов; восстанавливается после теста.
func stubNow(t *testing.T) {
	t.Helper()
	old := Now
	Now = func() time.Time { return time.Date(2026, 11, 25, 12, 0, 0, 0, msk) }
	t.Cleanup(func() { Now = old })
}

// goldenConfig — минимальный валидный манифест, воспроизводящий пример
// из спеки 6.5.
const goldenConfig = `release: v2026.11
default-branch: master
default-suffix: qa

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a
`

func TestRunGolden(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, goldenConfig)

	buf := &bytes.Buffer{}
	gl := &fakeGitLab{revisions: map[string]string{"aggredator/service-a": "1f86c981"}}
	reg := &fakeRegistry{}
	manifestPath := filepath.Join(filepath.Dir(config), "manifest.md")

	err := Run(context.Background(), gl, reg, log.New(buf, false), Options{
		Config:   config,
		Project:  "aggrelease",
		Manifest: manifestPath,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	// Типовой вывод лога (спека 6.5): отступы — 2 пробела на уровень
	// вложенности, значения From/To блока образа выравниваются по
	// одной колонке, git-блок — фиксированные два пробела после тега.
	// Цвета включены безусловно (спека 9): циан/болд — заголовки
	// релиза, жёлтый — имена и теги, зелёный — статус сервиса.
	want := "" +
		"*** Starting '\x1b[36m\x1b[1mRelease v2026.11 at 2026-11-25T12:00:00+03:00\x1b[0m\x1b[0m'...\n" +
		"\x1b[33mservice-a\x1b[0m, \x1b[1m1f86c981\x1b[0m@master:\n" +
		"  \x1b[32m==> Releasing service \x1b[1mservice-a\x1b[0m from git@host:aggredator/service-a.git at \x1b[1mmaster\x1b[0m:\x1b[0m\n" +
		"    >>> Image harbor.rnds.pro/aggredator/service-a\n" +
		"      From \x1b[33m[1f86c981-qa]: \x1b[0m harbor.rnds.pro/aggredator/service-a:1f86c981-qa\n" +
		"      To   \x1b[33m[v2026.11]:    \x1b[0m harbor.rnds.pro/aggrelease/aggredator-service-a:v2026.11\n" +
		"    >>> Repo git@host:aggredator/service-a.git\n" +
		"      From [\x1b[33m1f86c981\x1b[0m]:  git@host:aggredator/service-a.git~1f86c981@master\n" +
		"      To   [\x1b[33mv2026.11\x1b[0m]:  git@host:aggredator/service-a.git~1f86c981@v2026.11\n" +
		"*** Completed '\x1b[36m\x1b[1mRelease v2026.11 at 2026-11-25T12:00:00+03:00\x1b[0m\x1b[0m'\n"
	if got := buf.String(); got != want {
		t.Errorf("вывод лога не совпал:\n--- получено ---\n%s\n--- ожидалось ---\n%s", got, want)
	}

	// Git-тег: проект, имя, ревизия и сообщение (спека 6.5, шаг 3).
	if len(gl.created) != 1 {
		t.Fatalf("вызовов CreateTag = %d, want 1", len(gl.created))
	}
	call := gl.created[0]
	if call.project != "aggredator/service-a" {
		t.Errorf("CreateTag project = %q, want aggredator/service-a", call.project)
	}
	if call.tag != "v2026.11" || call.ref != "1f86c981" {
		t.Errorf("CreateTag = %+v, want tag v2026.11 на ref 1f86c981", call)
	}
	if call.message != "Release v2026.11 at 2026-11-25T12:00:00+03:00" {
		t.Errorf("сообщение тега = %q, want %q", call.message, "Release v2026.11 at 2026-11-25T12:00:00+03:00")
	}

	// Markdown-манифест релиза (спека 6.6): без хвостового перевода строки.
	wantMD := "## Services\n\n" +
		"* **Name**: `service-a`<br>**Version**: 1f86c981-qa" +
		"<br>**Image**: harbor.rnds.pro/aggrelease/aggredator-service-a:v2026.11"
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("чтение manifest.md: %v", err)
	}
	if got := string(data); got != wantMD {
		t.Errorf("manifest.md =\n%q\nwant\n%q", got, wantMD)
	}
}

func TestRunTagIdempotency(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, goldenConfig)

	// Тег существует и указывает на ту же ревизию (CommitID начинается
	// с короткого SHA) — повторное создание не выполняется (спека 6.4).
	gl := &fakeGitLab{
		revisions: map[string]string{"aggredator/service-a": "1f86c981"},
		tag:       &gitlab.Tag{Name: "v2026.11", CommitID: "1f86c9810123456789abcdef0123456789abcdef"},
	}
	buf := &bytes.Buffer{}

	err := Run(context.Background(), gl, &fakeRegistry{}, log.New(buf, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(gl.created) != 0 {
		t.Errorf("вызовов CreateTag = %d, want 0 (тег уже стоит на той же ревизии)", len(gl.created))
	}
	if !strings.Contains(buf.String(), "(already tagged)") {
		t.Errorf("лог не содержит пометку (already tagged):\n%s", buf.String())
	}
}

func TestRunTagOnOtherRevision(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, goldenConfig)

	// Тег существует, но указывает на другую ревизию: перезапись не
	// выполняется — release вызывает CreateTag, ошибку GitLab
	// пробрасываем с контекстом сервиса (спека 6.4).
	gitlabErr := errors.New("GitLab: Tag already exists")
	gl := &fakeGitLab{
		revisions: map[string]string{"aggredator/service-a": "1f86c981"},
		tag:       &gitlab.Tag{Name: "v2026.11", CommitID: "deadbeef0123456789abcdef0123456789abcdef"},
		createErr: gitlabErr,
	}

	err := Run(context.Background(), gl, &fakeRegistry{}, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err == nil {
		t.Fatal("Run = nil, want error")
	}
	if len(gl.created) != 1 {
		t.Errorf("вызовов CreateTag = %d, want 1", len(gl.created))
	}
	if !strings.Contains(err.Error(), "service service-a") {
		t.Errorf("ошибка = %q, want контекст сервиса", err.Error())
	}
	if !errors.Is(err, gitlabErr) {
		t.Errorf("ошибка = %q, want обёрнутую ошибку GitLab", err.Error())
	}
}

func TestRunImageSuffix(t *testing.T) {
	cases := []struct {
		name    string
		yaml    string
		wantTag string
	}{
		{
			name: "суффикс сервиса перекрывает default-суффикс",
			yaml: `release: v1
default-branch: master
default-suffix: qa

services:
  a:
    repo: git@host:g/a.git
    suffix: prod
    images: [harbor.rnds.pro/g/a]
`,
			wantTag: "11111111-prod",
		},
		{
			name: "default-суффикс применяется",
			yaml: `release: v1
default-branch: master
default-suffix: qa

services:
  a:
    repo: git@host:g/a.git
    images: [harbor.rnds.pro/g/a]
`,
			wantTag: "11111111-qa",
		},
		{
			name: "без суффиксов — тег без суффикса",
			yaml: `release: v1
default-branch: master

services:
  a:
    repo: git@host:g/a.git
    images: [harbor.rnds.pro/g/a]
`,
			wantTag: "11111111",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stubNow(t)
			config := writeConfig(t, tc.yaml)
			gl := &fakeGitLab{revisions: map[string]string{"g/a": "11111111"}}
			reg := &fakeRegistry{}

			err := Run(context.Background(), gl, reg, log.New(io.Discard, false), Options{
				Config:   config,
				Manifest: filepath.Join(t.TempDir(), "manifest.md"),
			})
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if len(reg.calls) != 1 {
				t.Fatalf("вызовов Retag = %d, want 1", len(reg.calls))
			}
			if got := reg.calls[0].image.Tag; got != tc.wantTag {
				t.Errorf("тег исходного образа = %q, want %q", got, tc.wantTag)
			}
		})
	}
}

func TestRunRetagOrder(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, `release: v1
default-branch: master

services:
  alpha:
    repo: git@host:aggredator/alpha.git
    images:
      - harbor.rnds.pro/aggredator/alpha
  beta:
    repo: git@host:aggredator/beta.git
    branch: release
    images:
      - harbor.rnds.pro/aggredator/beta
`)
	gl := &fakeGitLab{revisions: map[string]string{
		"aggredator/alpha": "aaaa1111",
		"aggredator/beta":  "bbbb2222",
	}}
	reg := &fakeRegistry{}

	err := Run(context.Background(), gl, reg, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	// Образы ретеггируются в порядке сервисов манифеста.
	if len(reg.calls) != 2 {
		t.Fatalf("вызовов Retag = %d, want 2", len(reg.calls))
	}
	if got := reg.calls[0].image.Repo; got != "aggredator/alpha" {
		t.Errorf("первый Retag = %q, want aggredator/alpha", got)
	}
	if got := reg.calls[1].image.Repo; got != "aggredator/beta" {
		t.Errorf("второй Retag = %q, want aggredator/beta", got)
	}

	// Git-теги — по одному на сервис, в порядке манифеста.
	if len(gl.created) != 2 {
		t.Fatalf("вызовов CreateTag = %d, want 2", len(gl.created))
	}
	if gl.created[0].project != "aggredator/alpha" || gl.created[1].project != "aggredator/beta" {
		t.Errorf("порядок CreateTag = [%s, %s], want [aggredator/alpha, aggredator/beta]",
			gl.created[0].project, gl.created[1].project)
	}

	// Ветка beta переопределена в манифесте, alpha — default-branch.
	if len(gl.revCalls) != 2 ||
		gl.revCalls[0].ref != "master" || gl.revCalls[1].ref != "release" {
		t.Errorf("вызовы Revision = %+v, want ref [master, release]", gl.revCalls)
	}
}

func TestRunGitTagOncePerService(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, `release: v1
default-branch: master

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a
      - harbor.rnds.pro/aggredator/service-a-worker
`)
	gl := &fakeGitLab{revisions: map[string]string{"aggredator/service-a": "1f86c981"}}
	reg := &fakeRegistry{}

	err := Run(context.Background(), gl, reg, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	// Оба образа ретеггированы, git-тег — один на сервис, после цикла
	// по образам (спека 6.5, шаг 4.4).
	if len(reg.calls) != 2 {
		t.Errorf("вызовов Retag = %d, want 2", len(reg.calls))
	}
	if len(gl.created) != 1 {
		t.Errorf("вызовов CreateTag = %d, want 1 (один тег на сервис)", len(gl.created))
	}
}

func TestRunBranchRequired(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, `release: v1

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a
`)

	err := Run(context.Background(), &fakeGitLab{}, &fakeRegistry{}, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err == nil {
		t.Fatal("Run = nil, want error")
	}
	if !strings.Contains(err.Error(), "service service-a: ветка не задана (branch или default-branch)") {
		t.Errorf("ошибка = %q, want %q", err.Error(),
			"service service-a: ветка не задана (branch или default-branch)")
	}
}

func TestRunRevisionError(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, goldenConfig)
	gl := &fakeGitLab{revErr: errors.New(`There is no "master" revision at aggredator/service-a`)}

	err := Run(context.Background(), gl, &fakeRegistry{}, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err == nil {
		t.Fatal("Run = nil, want error")
	}
	if !strings.Contains(err.Error(), "service service-a: There is no") {
		t.Errorf("ошибка = %q, want контекст сервиса и исходная ошибка", err.Error())
	}
}

// TestRunCandidateList: первый кандидат не найден (ref не найден при
// существующем проекте) — релиз продолжается со следующего (спека 6.3):
// ревизия найденной ветки в инфо-строке, ретеге, git-теге и Markdown.
func TestRunCandidateList(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, `release: v1
default-branch: "master qa-latest"
default-suffix: qa

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a
`)
	gl := &fakeGitLab{
		revisions: map[string]string{"aggredator/service-a": "dddd4444"},
		refErrs: map[string]error{
			"master": &gitlab.RevisionNotFoundError{Ref: "master", Project: "aggredator/service-a"},
		},
	}
	reg := &fakeRegistry{}
	buf := &bytes.Buffer{}
	manifestPath := filepath.Join(filepath.Dir(config), "manifest.md")

	err := Run(context.Background(), gl, reg, log.New(buf, false), Options{
		Config:   config,
		Manifest: manifestPath,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	// Ревизия запрашивалась дважды: сначала master, затем qa-latest.
	if len(gl.revCalls) != 2 ||
		gl.revCalls[0].ref != "master" || gl.revCalls[1].ref != "qa-latest" {
		t.Fatalf("вызовы Revision = %+v, want ref [master, qa-latest]", gl.revCalls)
	}
	// Ретег — тег исходного образа из ревизии найденной ветки.
	if len(reg.calls) != 1 || reg.calls[0].image.Tag != "dddd4444-qa" {
		t.Errorf("Retag = %+v, want тег исходного образа dddd4444-qa", reg.calls)
	}
	// Git-тег — на ревизии найденной ветки.
	if len(gl.created) != 1 || gl.created[0].ref != "dddd4444" {
		t.Errorf("CreateTag = %+v, want ref dddd4444", gl.created)
	}
	// Инфо-строка лога — с найденной веткой; WARNING — про пропуск.
	out := buf.String()
	if want := "\x1b[33mservice-a\x1b[0m, \x1b[1mdddd4444\x1b[0m@qa-latest:"; !strings.Contains(out, want) {
		t.Errorf("лог не содержит %q:\n%s", want, out)
	}
	if want := "WARNING: There is no 'master' revision at aggredator/service-a, trying 'qa-latest'"; !strings.Contains(out, want) {
		t.Errorf("лог не содержит WARNING-строку перебора:\n%s", out)
	}
	// Markdown — версия по ревизии найденной ветки.
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("чтение manifest.md: %v", err)
	}
	if !strings.Contains(string(data), "**Version**: dddd4444-qa") {
		t.Errorf("manifest.md не содержит версию dddd4444-qa:\n%s", data)
	}
}

// TestRunCandidatePriorityPositional: приоритет — позицией. Из трёх
// кандидатов существует только второй — релиз идёт по нему, третий
// не запрашивается.
func TestRunCandidatePriorityPositional(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, `release: v1
default-branch: ["qa-latest", "stable-latest", "prod-latest"]

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a
`)
	gl := &fakeGitLab{
		revisions: map[string]string{"aggredator/service-a": "bbbb2222"},
		refErrs: map[string]error{
			"qa-latest":   &gitlab.RevisionNotFoundError{Ref: "qa-latest", Project: "aggredator/service-a"},
			"prod-latest": &gitlab.RevisionNotFoundError{Ref: "prod-latest", Project: "aggredator/service-a"},
		},
	}
	reg := &fakeRegistry{}

	err := Run(context.Background(), gl, reg, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(gl.revCalls) != 2 ||
		gl.revCalls[0].ref != "qa-latest" || gl.revCalls[1].ref != "stable-latest" {
		t.Fatalf("вызовы Revision = %+v, want ref [qa-latest, stable-latest]", gl.revCalls)
	}
	if len(reg.calls) != 1 || reg.calls[0].image.Tag != "bbbb2222" {
		t.Errorf("Retag = %+v, want тег исходного образа bbbb2222", reg.calls)
	}
}

// TestRunCandidateNetworkError: ошибка, не связанная с «ref не найден»
// (сеть, 5xx), прерывает перебор — ровно один вызов Revision.
func TestRunCandidateNetworkError(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, `release: v1
default-branch: ["master", "qa-latest"]

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a
`)
	boom := errors.New("GitLab: connection reset")
	gl := &fakeGitLab{
		refErrs: map[string]error{
			"master": boom,
		},
	}

	err := Run(context.Background(), gl, &fakeRegistry{}, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err == nil {
		t.Fatal("Run = nil, want error")
	}
	if !errors.Is(err, boom) {
		t.Errorf("ошибка = %q, want обёрнутую исходную", err.Error())
	}
	if len(gl.revCalls) != 1 || gl.revCalls[0].ref != "master" {
		t.Errorf("вызовы Revision = %+v, want ровно один по master", gl.revCalls)
	}
}

// TestRunCandidateProjectMissingMidList: не найден сам проект — перебор
// не продолжается, релиз падает с первой ошибкой (спека 6.3).
func TestRunCandidateProjectMissingMidList(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, `release: v1
default-branch: ["master", "qa-latest"]

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a
`)
	gl := &fakeGitLab{
		refErrs: map[string]error{
			"master": &gitlab.RevisionNotFoundError{Ref: "master", Project: "aggredator/service-a", ProjectMissing: true},
		},
	}

	err := Run(context.Background(), gl, &fakeRegistry{}, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err == nil {
		t.Fatal("Run = nil, want error")
	}
	if want := "service service-a: There is no 'master' revision at aggredator/service-a"; !strings.Contains(err.Error(), want) {
		t.Errorf("ошибка = %q, want содержит %q", err.Error(), want)
	}
	if len(gl.revCalls) != 1 {
		t.Errorf("вызовов Revision = %d, want 1 (проект не найден — перебор не продолжается)", len(gl.revCalls))
	}
}

// TestRunCandidateExplicitBranchStrict: явная ветка сервиса перекрывает
// список целиком и жёстка: не найдена — ошибка без перебора кандидатов.
func TestRunCandidateExplicitBranchStrict(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, `release: v1
default-branch: ["qa-latest", "stable-latest"]

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    branch: release
    images:
      - harbor.rnds.pro/aggredator/service-a
`)
	gl := &fakeGitLab{
		refErrs: map[string]error{
			"release": &gitlab.RevisionNotFoundError{Ref: "release", Project: "aggredator/service-a"},
		},
	}

	err := Run(context.Background(), gl, &fakeRegistry{}, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err == nil {
		t.Fatal("Run = nil, want error")
	}
	if want := "service service-a: There is no 'release' revision at aggredator/service-a"; !strings.Contains(err.Error(), want) {
		t.Errorf("ошибка = %q, want содержит %q", err.Error(), want)
	}
	if len(gl.revCalls) != 1 || gl.revCalls[0].ref != "release" {
		t.Errorf("вызовы Revision = %+v, want ровно один по явной ветке", gl.revCalls)
	}
}

// TestRunCandidateExplicitBranchFound: явная ветка найдена — кандидаты
// default-branch не запрашиваются вовсе.
func TestRunCandidateExplicitBranchFound(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, `release: v1
default-branch: ["qa-latest", "stable-latest"]

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    branch: release
    images:
      - harbor.rnds.pro/aggredator/service-a
`)
	gl := &fakeGitLab{
		revisions: map[string]string{"aggredator/service-a": "eeee5555"},
		refErrs: map[string]error{
			"qa-latest":     &gitlab.RevisionNotFoundError{Ref: "qa-latest", Project: "aggredator/service-a"},
			"stable-latest": &gitlab.RevisionNotFoundError{Ref: "stable-latest", Project: "aggredator/service-a"},
		},
	}

	err := Run(context.Background(), gl, &fakeRegistry{}, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(gl.revCalls) != 1 || gl.revCalls[0].ref != "release" {
		t.Errorf("вызовы Revision = %+v, want ровно один по явной ветке", gl.revCalls)
	}
	if len(gl.created) != 1 || gl.created[0].ref != "eeee5555" {
		t.Errorf("CreateTag = %+v, want ref eeee5555", gl.created)
	}
}

// TestRunSingleCandidateKeepsError: кандидат один — ошибка «ревизия не
// найдена» возвращается как раньше, без warning (спека 6.3).
func TestRunSingleCandidateKeepsError(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, goldenConfig)
	gl := &fakeGitLab{
		refErrs: map[string]error{
			"master": &gitlab.RevisionNotFoundError{Ref: "master", Project: "aggredator/service-a"},
		},
	}
	buf := &bytes.Buffer{}

	err := Run(context.Background(), gl, &fakeRegistry{}, log.New(buf, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err == nil {
		t.Fatal("Run = nil, want error")
	}
	if want := "service service-a: There is no 'master' revision at aggredator/service-a"; !strings.Contains(err.Error(), want) {
		t.Errorf("ошибка = %q, want содержит %q", err.Error(), want)
	}
	if len(gl.revCalls) != 1 {
		t.Errorf("вызовов Revision = %d, want 1 (кандидат один)", len(gl.revCalls))
	}
	if strings.Contains(buf.String(), "WARNING") {
		t.Errorf("для единственного кандидата warning не ожидается:\n%s", buf.String())
	}
}

// TestRunCandidateListExhausted: ни один кандидат не найден — релиз
// падает с ошибкой про последнюю ветку; warning по всем, кроме
// последней (спека 6.3).
func TestRunCandidateListExhausted(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, `release: v1
default-branch: "master qa-latest"

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a
`)
	gl := &fakeGitLab{
		refErrs: map[string]error{
			"master":    &gitlab.RevisionNotFoundError{Ref: "master", Project: "aggredator/service-a"},
			"qa-latest": &gitlab.RevisionNotFoundError{Ref: "qa-latest", Project: "aggredator/service-a"},
		},
	}
	buf := &bytes.Buffer{}

	err := Run(context.Background(), gl, &fakeRegistry{}, log.New(buf, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err == nil {
		t.Fatal("Run = nil, want error")
	}
	if want := "service service-a: There is no 'qa-latest' revision at aggredator/service-a"; !strings.Contains(err.Error(), want) {
		t.Errorf("ошибка = %q, want содержит %q", err.Error(), want)
	}
	if len(gl.revCalls) != 2 {
		t.Errorf("вызовов Revision = %d, want 2 (по числу кандидатов)", len(gl.revCalls))
	}
	out := buf.String()
	if want := "WARNING: There is no 'master' revision at aggredator/service-a, trying 'qa-latest'"; !strings.Contains(out, want) {
		t.Errorf("лог не содержит WARNING-строку перебора:\n%s", out)
	}
	if got := strings.Count(out, "WARNING:"); got != 1 {
		t.Errorf("WARNING-строк в логе = %d, want 1 (последний кандидат — без warning)", got)
	}
}

// TestRunBranchRequiredEmptyList: default-branch — пустая строка (пустой
// список кандидатов) без явной ветки — прежняя ошибка «ветка не задана».
func TestRunBranchRequiredEmptyList(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, `release: v1
default-branch: ""

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a
`)

	err := Run(context.Background(), &fakeGitLab{}, &fakeRegistry{}, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
	})
	if err == nil {
		t.Fatal("Run = nil, want error")
	}
	if !strings.Contains(err.Error(), "service service-a: ветка не задана (branch или default-branch)") {
		t.Errorf("ошибка = %q, want %q", err.Error(),
			"service service-a: ветка не задана (branch или default-branch)")
	}
}

func TestRunBranchOverride(t *testing.T) {
	config := writeConfig(t, `release: v1
default-branch: ["qa-latest", "stable-latest"]

services:
  alpha:
    repo: git@host:aggredator/alpha.git
    images:
      - harbor.rnds.pro/aggredator/alpha
  beta:
    repo: git@host:aggredator/beta.git
    branch: release
    images:
      - harbor.rnds.pro/aggredator/beta
`)
	gl := &fakeGitLab{revisions: map[string]string{
		"aggredator/alpha": "aaaa1111",
		"aggredator/beta":  "bbbb2222",
	}}
	reg := &fakeRegistry{}

	err := Run(context.Background(), gl, reg, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
		Branches: map[string]string{"beta": "9573fff4"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(gl.revCalls) != 2 ||
		gl.revCalls[0].ref != "qa-latest" || gl.revCalls[1].ref != "9573fff4" {
		t.Errorf("вызовы Revision = %+v, want ref [qa-latest, 9573fff4] (beta — без перебора)", gl.revCalls)
	}
	if gl.revCalls[1].project != "aggredator/beta" {
		t.Errorf("Revision project = %q, want aggredator/beta", gl.revCalls[1].project)
	}

	if len(gl.created) != 2 {
		t.Fatalf("вызовов CreateTag = %d, want 2", len(gl.created))
	}
	if gl.created[0].ref != "aaaa1111" || gl.created[1].ref != "bbbb2222" {
		t.Errorf("CreateTag = %+v, want ref [aaaa1111, bbbb2222]", gl.created)
	}

	if len(reg.calls) != 2 || reg.calls[0].image.Tag != "aaaa1111" || reg.calls[1].image.Tag != "bbbb2222" {
		t.Errorf("Retag = %+v, want теги исходных образов [aaaa1111, bbbb2222]", reg.calls)
	}
}

func TestRunBranchOverrideRefMissing(t *testing.T) {
	config := writeConfig(t, `release: v1
default-branch: ["qa-latest", "stable-latest"]

services:
  beta:
    repo: git@host:aggredator/beta.git
    images:
      - harbor.rnds.pro/aggredator/beta
`)
	gl := &fakeGitLab{
		refErrs: map[string]error{
			"9573fff4": &gitlab.RevisionNotFoundError{Ref: "9573fff4", Project: "aggredator/beta"},
		},
	}

	err := Run(context.Background(), gl, &fakeRegistry{}, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
		Branches: map[string]string{"beta": "9573fff4"},
	})
	if err == nil {
		t.Fatal("Run = nil, want error")
	}
	if want := "service beta: There is no '9573fff4' revision at aggredator/beta"; !strings.Contains(err.Error(), want) {
		t.Errorf("ошибка = %q, want содержит %q", err.Error(), want)
	}
	if len(gl.revCalls) != 1 || gl.revCalls[0].ref != "9573fff4" {
		t.Errorf("вызовы Revision = %+v, want ровно один по override-ref", gl.revCalls)
	}
}

func TestRunBranchOverrideGhost(t *testing.T) {
	config := writeConfig(t, goldenConfig)
	gl := &fakeGitLab{revisions: map[string]string{"aggredator/service-a": "1f86c981"}}
	reg := &fakeRegistry{}

	err := Run(context.Background(), gl, reg, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
		Branches: map[string]string{"ghost": "9573fff4"},
	})
	if err == nil {
		t.Fatal("Run = nil, want error")
	}
	if want := "манифест " + config + ": переопределение ветки: сервис ghost не найден в манифесте"; !strings.Contains(err.Error(), want) {
		t.Errorf("ошибка = %q, want содержит %q", err.Error(), want)
	}
	if len(gl.revCalls) != 0 || len(gl.created) != 0 || len(reg.calls) != 0 {
		t.Errorf("побочные эффекты: Revision = %d, CreateTag = %d, Retag = %d, want нулевые",
			len(gl.revCalls), len(gl.created), len(reg.calls))
	}
}

func TestRunBranchOverrideDotLegacy(t *testing.T) {
	config := writeConfig(t, `release: v1
default-branch: master

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a

  .legacy:
    repo: git@host:aggredator/legacy.git
    images:
      - harbor.rnds.pro/aggredator/legacy
`)
	gl := &fakeGitLab{revisions: map[string]string{"aggredator/service-a": "1f86c981"}}
	reg := &fakeRegistry{}

	err := Run(context.Background(), gl, reg, log.New(io.Discard, false), Options{
		Config:   config,
		Manifest: filepath.Join(t.TempDir(), "manifest.md"),
		Branches: map[string]string{".legacy": "9573fff4"},
	})
	if err == nil {
		t.Fatal("Run = nil, want error")
	}
	if want := ": переопределение ветки: сервис .legacy не найден в манифесте"; !strings.Contains(err.Error(), want) {
		t.Errorf("ошибка = %q, want содержит %q", err.Error(), want)
	}
	if len(gl.revCalls) != 0 || len(gl.created) != 0 || len(reg.calls) != 0 {
		t.Errorf("побочные эффекты: Revision = %d, CreateTag = %d, Retag = %d, want нулевые",
			len(gl.revCalls), len(gl.created), len(reg.calls))
	}
}

func TestRunNameOverridesManifest(t *testing.T) {
	stubNow(t)
	config := writeConfig(t, goldenConfig) // release: v2026.11
	gl := &fakeGitLab{revisions: map[string]string{"aggredator/service-a": "1f86c981"}}
	reg := &fakeRegistry{}
	manifestPath := filepath.Join(t.TempDir(), "manifest.md")

	err := Run(context.Background(), gl, reg, log.New(io.Discard, false), Options{
		Config:   config,
		Name:     "v9.9.9",
		Manifest: manifestPath,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	// Имя релиза из опций перекрывает поле release манифеста: теги
	// образов, git-тег и сообщение используют его.
	if len(reg.calls) != 1 || reg.calls[0].newTag != "v9.9.9" {
		t.Errorf("Retag = %+v, want newTag v9.9.9", reg.calls)
	}
	if len(gl.created) != 1 || gl.created[0].tag != "v9.9.9" {
		t.Errorf("CreateTag = %+v, want tag v9.9.9", gl.created)
	}
	if gl.created[0].message != "Release v9.9.9 at 2026-11-25T12:00:00+03:00" {
		t.Errorf("сообщение тега = %q, want %q", gl.created[0].message,
			"Release v9.9.9 at 2026-11-25T12:00:00+03:00")
	}

	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("чтение manifest.md: %v", err)
	}
	if !strings.Contains(string(data), "aggredator/service-a:v9.9.9") {
		t.Errorf("manifest.md не содержит образ с тегом v9.9.9:\n%s", data)
	}
}
