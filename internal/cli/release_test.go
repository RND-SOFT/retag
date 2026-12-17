package cli

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RnD-Soft/retag/internal/gitlab"
	"github.com/RnD-Soft/retag/internal/release"
)

// fakeReleaseGitLab — фейк release.GitLabAPI: ревизии из карты, GetTag —
// тега нет (nil), CreateTag записывается.
type fakeReleaseGitLab struct {
	revisions map[string]string // project → ревизия
	created   []releaseCreateCall
	revCalls  []releaseRevCall
}

type releaseRevCall struct {
	project string
	ref     string
}

// releaseCreateCall — зафиксированный вызов CreateTag.
type releaseCreateCall struct {
	project string
	tag     string
	ref     string
	message string
}

// Проверка реализации интерфейса фейком (на этапе компиляции).
var _ release.GitLabAPI = (*fakeReleaseGitLab)(nil)

func (f *fakeReleaseGitLab) Revision(ctx context.Context, project, ref string) (string, error) {
	f.revCalls = append(f.revCalls, releaseRevCall{project: project, ref: ref})
	if rev, ok := f.revisions[project]; ok {
		return rev, nil
	}
	return "", fmt.Errorf("нет ревизии для проекта %q", project)
}

func (f *fakeReleaseGitLab) GetTag(ctx context.Context, project, tag string) (*gitlab.Tag, error) {
	return nil, nil
}

func (f *fakeReleaseGitLab) CreateTag(ctx context.Context, project, tag, ref, message string) error {
	f.created = append(f.created, releaseCreateCall{project: project, tag: tag, ref: ref, message: message})
	return nil
}

// stubGitLabClient подменяет фабрику клиентов GitLab фейком;
// восстанавливается после теста.
func stubGitLabClient(t *testing.T, fake *fakeReleaseGitLab) {
	t.Helper()
	old := newGitLabClient
	newGitLabClient = func() (release.GitLabAPI, error) { return fake, nil }
	t.Cleanup(func() { newGitLabClient = old })
}

// releaseConfigYAML — минимальный валидный манифест релиза (по образцу
// спеки 5).
const releaseConfigYAML = `release: v1
default-branch: master
default-suffix: qa

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a
`

// writeReleaseConfig записывает манифест релиза в t.TempDir и возвращает
// путь к нему.
func writeReleaseConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "release.yml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("запись манифеста: %v", err)
	}
	return path
}

// TestReleaseRun: release.Run вызывается с собранными опциями —
// Markdown-манифест создан (спека 6.6), git-тег поставлен (спека 6.5),
// образы ретеггированы, лог сценария напечатан.
func TestReleaseRun(t *testing.T) {
	cfg := writeReleaseConfig(t, releaseConfigYAML)
	manifestPath := filepath.Join(filepath.Dir(cfg), "out.md")

	gl := &fakeReleaseGitLab{revisions: map[string]string{"aggredator/service-a": "1f86c981"}}
	stubGitLabClient(t, gl)
	reg := &fakeRegistryClient{}
	stubRegistryClient(t, reg)

	buf, err := runCommand(t, "release", "--config="+cfg, "--manifest="+manifestPath)
	if err != nil {
		t.Fatalf("release: %v", err)
	}

	// Markdown-манифест релиза (спека 6.6).
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("чтение манифеста: %v", err)
	}
	for _, want := range []string{"## Services", "service-a", "1f86c981-qa", ":v1"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("manifest.md не содержит %q:\n%s", want, data)
		}
	}

	// Git-тег создан (спека 6.5, шаг 4.4).
	if len(gl.created) != 1 {
		t.Fatalf("вызовов CreateTag = %d, want 1", len(gl.created))
	}
	call := gl.created[0]
	if call.tag != "v1" || call.project != "aggredator/service-a" {
		t.Errorf("CreateTag = %+v, want тег v1 в aggredator/service-a", call)
	}
	if call.ref != "1f86c981" {
		t.Errorf("CreateTag ref = %q, want 1f86c981", call.ref)
	}
	if !strings.HasPrefix(call.message, "Release v1 at ") {
		t.Errorf("CreateTag message = %q, want префикс Release v1 at ", call.message)
	}

	// Образы ретеггированы в имя релиза.
	if len(reg.calls) != 1 {
		t.Fatalf("вызовов Retag = %d, want 1", len(reg.calls))
	}
	if reg.calls[0].newTag != "v1" {
		t.Errorf("newTag = %q, want v1 (имя релиза)", reg.calls[0].newTag)
	}
	if len(reg.apis) != 1 || reg.apis[0] != "harbor" {
		t.Errorf("api = %v, want [harbor] (дефолт)", reg.apis)
	}

	// Лог сценария (спека 6.5).
	for _, want := range []string{"*** Starting", "*** Completed", ">>> Image", ">>> Repo"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("лог не содержит %q:\n%s", want, buf.String())
		}
	}
}

// TestReleaseNameFlag: --name перекрывает поле release манифеста
// (спека 4.3).
func TestReleaseNameFlag(t *testing.T) {
	cfg := writeReleaseConfig(t, releaseConfigYAML) // release: v1
	manifestPath := filepath.Join(filepath.Dir(cfg), "out.md")

	gl := &fakeReleaseGitLab{revisions: map[string]string{"aggredator/service-a": "1f86c981"}}
	stubGitLabClient(t, gl)
	reg := &fakeRegistryClient{}
	stubRegistryClient(t, reg)

	_, err := runCommand(t, "release", "--config="+cfg, "--name=v9.9.9", "--manifest="+manifestPath)
	if err != nil {
		t.Fatalf("release: %v", err)
	}
	if len(gl.created) != 1 || gl.created[0].tag != "v9.9.9" {
		t.Errorf("CreateTag = %+v, want тег v9.9.9", gl.created)
	}
	if len(reg.calls) != 1 || reg.calls[0].newTag != "v9.9.9" {
		t.Errorf("Retag = %+v, want newTag v9.9.9", reg.calls)
	}
}

// TestReleaseProjectOption: --project передаётся в Retag как целевой
// проект promotion (спека 4.3).
func TestReleaseProjectOption(t *testing.T) {
	cfg := writeReleaseConfig(t, releaseConfigYAML)
	manifestPath := filepath.Join(filepath.Dir(cfg), "out.md")

	gl := &fakeReleaseGitLab{revisions: map[string]string{"aggredator/service-a": "1f86c981"}}
	stubGitLabClient(t, gl)
	reg := &fakeRegistryClient{}
	stubRegistryClient(t, reg)

	_, err := runCommand(t, "release", "--config="+cfg, "--project=aggrelease", "--manifest="+manifestPath)
	if err != nil {
		t.Fatalf("release: %v", err)
	}
	if len(reg.calls) != 1 {
		t.Fatalf("вызовов Retag = %d, want 1", len(reg.calls))
	}
	if got := reg.calls[0].newProject; got != "aggrelease" {
		t.Errorf("newProject = %q, want aggrelease", got)
	}
}

// TestBuildReleaseOptions — табличный тест precedence опций release
// (флаг > env > default).
func TestBuildReleaseOptions(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		args []string
		want releaseOptions
	}{
		{
			name: "дефолты",
			args: nil,
			want: releaseOptions{config: "./release.yml", api: "harbor", manifest: "./manifest.md"},
		},
		{
			name: "env перекрывает дефолты",
			env: map[string]string{
				"RETAG_RELEASE_CONFIG":   "/env/release.yml",
				"RETAG_RELEASE_NAME":     "v2",
				"RETAG_RELEASE_PROJECT":  "aggrelease",
				"RETAG_RELEASE_API":      "v2api",
				"RETAG_RELEASE_MANIFEST": "/env/manifest.md",
			},
			args: nil,
			want: releaseOptions{
				config:   "/env/release.yml",
				name:     "v2",
				project:  "aggrelease",
				api:      "v2api",
				manifest: "/env/manifest.md",
			},
		},
		{
			name: "флаг перекрывает env",
			env: map[string]string{
				"RETAG_RELEASE_CONFIG": "/env/release.yml",
				"RETAG_RELEASE_NAME":   "v2",
			},
			args: []string{
				"--config=/flag/release.yml", "--name=v3",
				"--project=p", "--api=harbor", "--manifest=/flag/manifest.md",
			},
			want: releaseOptions{
				config:   "/flag/release.yml",
				name:     "v3",
				project:  "p",
				api:      "harbor",
				manifest: "/flag/manifest.md",
			},
		},
		{
			name: "env RETAG_RELEASE_BRANCH — одна пара",
			env:  map[string]string{"RETAG_RELEASE_BRANCH": "auth=12fe35ae"},
			want: releaseOptions{config: "./release.yml", api: "harbor", manifest: "./manifest.md",
				branches: map[string]string{"auth": "12fe35ae"}},
		},
		{
			name: "env RETAG_RELEASE_BRANCH — несколько пар через запятую",
			env:  map[string]string{"RETAG_RELEASE_BRANCH": "filatorgo=9573fff4, auth=12fe35ae"},
			want: releaseOptions{config: "./release.yml", api: "harbor", manifest: "./manifest.md",
				branches: map[string]string{"filatorgo": "9573fff4", "auth": "12fe35ae"}},
		},
		{
			name: "несколько --branch флагов",
			args: []string{"--branch=filatorgo=9573fff4", "--branch=auth=12fe35ae"},
			want: releaseOptions{config: "./release.yml", api: "harbor", manifest: "./manifest.md",
				branches: map[string]string{"filatorgo": "9573fff4", "auth": "12fe35ae"}},
		},
		{
			name: "один --branch флаг вытесняет env целиком",
			env:  map[string]string{"RETAG_RELEASE_BRANCH": "a=1,b=2"},
			args: []string{"--branch=a=3"},
			want: releaseOptions{config: "./release.yml", api: "harbor", manifest: "./manifest.md",
				branches: map[string]string{"a": "3"}},
		},
		{
			name: "пустой env RETAG_RELEASE_BRANCH — без переопределений",
			env:  map[string]string{"RETAG_RELEASE_BRANCH": ""},
			want: releaseOptions{config: "./release.yml", api: "harbor", manifest: "./manifest.md"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cmd := newReleaseCmd()
			if err := cmd.ParseFlags(tc.args); err != nil {
				t.Fatalf("ParseFlags: %v", err)
			}
			got, err := buildReleaseOptions(cmd)
			if err != nil {
				t.Fatalf("buildReleaseOptions: %v", err)
			}
			if got.config != tc.want.config || got.name != tc.want.name ||
				got.project != tc.want.project || got.api != tc.want.api ||
				got.manifest != tc.want.manifest || !maps.Equal(got.branches, tc.want.branches) {
				t.Errorf("опции = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestReleaseMissingGitLabEnv: отсутствующие переменные GitLab дают
// понятные ошибки (спека 7.1). Фабрика НЕ подменяется.
func TestReleaseMissingGitLabEnv(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "не задан endpoint",
			env:  map[string]string{"GITLAB_API_ENDPOINT": "", "CI_API_V4_URL": "", "GITLAB_API_PRIVATE_TOKEN": ""},
			want: "GITLAB_API_ENDPOINT или CI_API_V4_URL не задан",
		},
		{
			name: "не задан токен",
			env: map[string]string{
				"GITLAB_API_ENDPOINT":      "https://gitlab.example/api/v4",
				"GITLAB_API_PRIVATE_TOKEN": "",
			},
			want: "GITLAB_API_PRIVATE_TOKEN не задан",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			_, err := runCommand(t, "release")
			if err == nil {
				t.Fatal("ошибка = nil, want понятная ошибка про env")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("ошибка = %q, want содержит %q", err.Error(), tc.want)
			}
		})
	}
}

// TestReleaseNoArgs: команда не принимает позиционных аргументов.
func TestReleaseNoArgs(t *testing.T) {
	gl := &fakeReleaseGitLab{}
	stubGitLabClient(t, gl)

	_, err := runCommand(t, "release", "unexpected")
	if err == nil {
		t.Fatal("ошибка = nil, want ошибка лишнего аргумента")
	}
}

func TestReleaseBranchFlagErrors(t *testing.T) {
	cases := []struct {
		name string
		env  string
		args []string
		want string
	}{
		{
			name: "флаг без =",
			args: []string{"--branch=filatorgo"},
			want: `ветка сервиса: ожидается формат <сервис>=<ref>, получено "filatorgo"`,
		},
		{
			name: "env без =",
			env:  "filatorgo",
			want: `ветка сервиса: ожидается формат <сервис>=<ref>, получено "filatorgo"`,
		},
		{
			name: "env с хвостовой запятой",
			env:  "auth=12fe35ae,",
			want: `ветка сервиса: ожидается формат <сервис>=<ref>, получено ""`,
		},
		{
			name: "env с двойной запятой",
			env:  "a=1,,b=2",
			want: `ветка сервиса: ожидается формат <сервис>=<ref>, получено ""`,
		},
		{
			name: "env из одной запятой",
			env:  ",",
			want: `ветка сервиса: ожидается формат <сервис>=<ref>, получено ""`,
		},
		{
			name: "пустой сервис",
			args: []string{"--branch==9573fff4"},
			want: `ветка сервиса: пустое имя сервиса в "=9573fff4"`,
		},
		{
			name: "пустой ref",
			args: []string{"--branch=filatorgo="},
			want: "ветка сервиса: пустой ref для сервиса filatorgo",
		},
		{
			name: "пустой ref с пробелами",
			args: []string{"--branch=filatorgo= "},
			want: "ветка сервиса: пустой ref для сервиса filatorgo",
		},
		{
			name: "дубликат сервиса в флагах",
			args: []string{"--branch=auth=12fe35ae", "--branch=auth=9573fff4"},
			want: "ветка сервиса: сервис auth указан более одного раза",
		},
		{
			name: "дубликат сервиса в env",
			env:  "auth=12fe35ae,auth=9573fff4",
			want: "ветка сервиса: сервис auth указан более одного раза",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.env != "" {
				t.Setenv("RETAG_RELEASE_BRANCH", tc.env)
			}
			gl := &fakeReleaseGitLab{}
			stubGitLabClient(t, gl)

			_, err := runCommand(t, append([]string{"release"}, tc.args...)...)
			if err == nil {
				t.Fatal("ошибка = nil, want ошибку парсинга пар")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("ошибка = %q, want содержит %q", err.Error(), tc.want)
			}
			if len(gl.revCalls) != 0 || len(gl.created) != 0 {
				t.Errorf("побочные эффекты: Revision = %d, CreateTag = %d, want нулевые",
					len(gl.revCalls), len(gl.created))
			}
		})
	}
}

func TestReleaseBranchTrim(t *testing.T) {
	cases := []struct {
		name string
		env  string
		args []string
		want map[string]string
	}{
		{
			name: "флаг с пробелами",
			args: []string{"--branch= service = 9573fff4 "},
			want: map[string]string{"service": "9573fff4"},
		},
		{
			name: "env с пробелами после запятой",
			env:  "service = 9573fff4 , auth=12fe35ae",
			want: map[string]string{"service": "9573fff4", "auth": "12fe35ae"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.env != "" {
				t.Setenv("RETAG_RELEASE_BRANCH", tc.env)
			}
			cmd := newReleaseCmd()
			if err := cmd.ParseFlags(tc.args); err != nil {
				t.Fatalf("ParseFlags: %v", err)
			}
			got, err := buildReleaseOptions(cmd)
			if err != nil {
				t.Fatalf("buildReleaseOptions: %v", err)
			}
			if !maps.Equal(got.branches, tc.want) {
				t.Errorf("branches = %v, want %v", got.branches, tc.want)
			}
		})
	}
}

func TestReleaseBranchFlagEndToEnd(t *testing.T) {
	cfg := writeReleaseConfig(t, releaseConfigYAML)
	manifestPath := filepath.Join(filepath.Dir(cfg), "out.md")

	gl := &fakeReleaseGitLab{revisions: map[string]string{"aggredator/service-a": "1f86c981"}}
	stubGitLabClient(t, gl)
	reg := &fakeRegistryClient{}
	stubRegistryClient(t, reg)

	_, err := runCommand(t, "release", "--config="+cfg, "--manifest="+manifestPath,
		"--branch=service-a=9573fff4")
	if err != nil {
		t.Fatalf("release: %v", err)
	}
	if len(gl.revCalls) != 1 || gl.revCalls[0].ref != "9573fff4" {
		t.Errorf("вызовы Revision = %+v, want ровно один по ref 9573fff4", gl.revCalls)
	}
	if gl.revCalls[0].project != "aggredator/service-a" {
		t.Errorf("Revision project = %q, want aggredator/service-a", gl.revCalls[0].project)
	}
	if len(gl.created) != 1 || gl.created[0].ref != "1f86c981" {
		t.Errorf("CreateTag = %+v, want ref 1f86c981", gl.created)
	}
}
