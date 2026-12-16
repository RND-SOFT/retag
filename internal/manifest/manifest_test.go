package manifest

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeFile записывает содержимое в файл во временной директории и
// возвращает путь к нему.
func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("запись %s: %v", path, err)
	}
	return path
}

// validYAML — минимальный валидный манифест: два сервиса в заданном
// порядке, значения по умолчанию и переопределения branch/suffix.
const validYAML = `release: v2026.11
default-branch: master
default-suffix: qa

services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a
  service-b:
    repo: https://br.rnds.pro/aggredator/service-b.git
    branch: release
    suffix: prod
    images:
      - harbor.rnds.pro/aggredator/service-b
      - harbor.rnds.pro/aggredator/service-b-worker
`

func TestLoad(t *testing.T) {
	path := writeFile(t, t.TempDir(), "release.yml", validYAML)

	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load(%q): %v", path, err)
	}

	if m.Release != "v2026.11" {
		t.Errorf("Release = %q, want %q", m.Release, "v2026.11")
	}
	if m.DefaultBranch != "master" {
		t.Errorf("DefaultBranch = %q, want %q", m.DefaultBranch, "master")
	}
	if m.DefaultSuffix != "qa" {
		t.Errorf("DefaultSuffix = %q, want %q", m.DefaultSuffix, "qa")
	}
	if len(m.Services) != 2 {
		t.Fatalf("len(Services) = %d, want 2", len(m.Services))
	}

	// Порядок сервисов — порядок следования в документе.
	a, b := m.Services[0], m.Services[1]
	if a.Name != "service-a" || b.Name != "service-b" {
		t.Errorf("порядок сервисов = [%s, %s], want [service-a, service-b]", a.Name, b.Name)
	}

	// service-a: ветка и суффикс берутся из значений по умолчанию (поля пустые).
	if a.Repo != "git@host:aggredator/service-a.git" {
		t.Errorf("service-a Repo = %q", a.Repo)
	}
	if a.Branch != "" || a.Suffix != "" {
		t.Errorf("service-a Branch/Suffix = %q/%q, want пустые (значения по умолчанию)", a.Branch, a.Suffix)
	}
	if want := []string{"harbor.rnds.pro/aggredator/service-a"}; !slices.Equal(a.Images, want) {
		t.Errorf("service-a Images = %v, want %v", a.Images, want)
	}

	// service-b: переопределения branch и suffix.
	if b.Repo != "https://br.rnds.pro/aggredator/service-b.git" {
		t.Errorf("service-b Repo = %q", b.Repo)
	}
	if b.Branch != "release" {
		t.Errorf("service-b Branch = %q, want %q", b.Branch, "release")
	}
	if b.Suffix != "prod" {
		t.Errorf("service-b Suffix = %q, want %q", b.Suffix, "prod")
	}
	if want := []string{
		"harbor.rnds.pro/aggredator/service-b",
		"harbor.rnds.pro/aggredator/service-b-worker",
	}; !slices.Equal(b.Images, want) {
		t.Errorf("service-b Images = %v, want %v", b.Images, want)
	}
}

// TestLoadServicesOrder — табличный тест на сохранение порядка сервисов
// (порядок следования в документе, отключённые сервисы пропускаются).
func TestLoadServicesOrder(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		want []string
	}{
		{
			name: "порядок документа сохраняется",
			yaml: `release: v1
services:
  zulu:
    repo: git@h:g/zulu.git
    images: [r/i]
  alpha:
    repo: git@h:g/alpha.git
    images: [r/i]
  mike:
    repo: git@h:g/mike.git
    images: [r/i]
`,
			want: []string{"zulu", "alpha", "mike"},
		},
		{
			name: "отключённый сервис пропускается, порядок остальных сохраняется",
			yaml: `release: v1
services:
  .disabled:
    repo: git@h:g/legacy.git
    images: [r/i]
  first:
    repo: git@h:g/first.git
    images: [r/i]
  .hidden:
    repo: git@h:g/old.git
    images: [r/i]
  second:
    repo: git@h:g/second.git
    images: [r/i]
`,
			want: []string{"first", "second"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeFile(t, t.TempDir(), "release.yml", tc.yaml)
			m, err := Load(path)
			if err != nil {
				t.Fatalf("Load(%q): %v", path, err)
			}
			got := make([]string, 0, len(m.Services))
			for _, svc := range m.Services {
				got = append(got, svc.Name)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("порядок сервисов = %v, want %v", got, tc.want)
			}
		})
	}
}

// templateYAML — манифест с шаблоном: имя релиза из переменной окружения
// или значение по умолчанию.
const templateYAML = `release: {{ env "RETAG_MANIFEST_TEST_VAR" | default "manual" }}
services:
  service-a:
    repo: git@host:aggredator/service-a.git
    images:
      - harbor.rnds.pro/aggredator/service-a
`

func TestLoadTemplateEnv(t *testing.T) {
	t.Run("переменная задана", func(t *testing.T) {
		t.Setenv("RETAG_MANIFEST_TEST_VAR", "feature-branch")
		path := writeFile(t, t.TempDir(), "release.yml", templateYAML)

		m, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q): %v", path, err)
		}
		if m.Release != "feature-branch" {
			t.Errorf("Release = %q, want %q", m.Release, "feature-branch")
		}
	})

	t.Run("переменная не задана — значение по умолчанию", func(t *testing.T) {
		os.Unsetenv("RETAG_MANIFEST_TEST_VAR")
		path := writeFile(t, t.TempDir(), "release.yml", templateYAML)

		m, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q): %v", path, err)
		}
		if m.Release != "manual" {
			t.Errorf("Release = %q, want %q", m.Release, "manual")
		}
	})
}

func TestLoadFallbackBranch(t *testing.T) {
	t.Run("ключ задан", func(t *testing.T) {
		path := writeFile(t, t.TempDir(), "release.yml", `release: v1
fallback-branch: qa-latest
default-branch: master

services:
  a:
    repo: git@h:g/a.git
    images: [r/i]
`)
		m, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q): %v", path, err)
		}
		if m.FallbackBranch != "qa-latest" {
			t.Errorf("FallbackBranch = %q, want %q", m.FallbackBranch, "qa-latest")
		}
		if m.DefaultBranch != "master" {
			t.Errorf("DefaultBranch = %q, want %q", m.DefaultBranch, "master")
		}
	})

	t.Run("ключ отсутствует", func(t *testing.T) {
		path := writeFile(t, t.TempDir(), "release.yml", validYAML)
		m, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q): %v", path, err)
		}
		if m.FallbackBranch != "" {
			t.Errorf("FallbackBranch = %q, want пустое (ключ не задан)", m.FallbackBranch)
		}
	})
}

func TestLoadValidation(t *testing.T) {
	cases := []struct {
		name string
		yaml string
		want string
	}{
		{
			name: "нет release",
			yaml: `default-branch: master
services:
  a:
    repo: git@h:g/a.git
    images: [r/i]
`,
			want: "поле release обязательно",
		},
		{
			name: "нет repo",
			yaml: `release: v1
services:
  service-a:
    branch: master
    images: [r/i]
`,
			want: "services.service-a.repo обязательно",
		},
		{
			name: "нет images",
			yaml: `release: v1
services:
  service-a:
    repo: git@h:g/a.git
`,
			want: "services.service-a.images обязательно",
		},
		{
			name: "пустой список images",
			yaml: `release: v1
services:
  service-a:
    repo: git@h:g/a.git
    images: []
`,
			want: "services.service-a.images обязательно",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeFile(t, t.TempDir(), "release.yml", tc.yaml)
			m, err := Load(path)
			if err == nil {
				t.Fatalf("Load(%q) = %+v, want error", path, m)
			}
			// Ошибка валидации содержит путь файла и причину.
			if !strings.Contains(err.Error(), "манифест "+path+": ") {
				t.Errorf("ошибка = %q, want префикс %q", err.Error(), "манифест "+path+": ")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("ошибка = %q, want содержит %q", err.Error(), tc.want)
			}
		})
	}
}

func TestLoadErrors(t *testing.T) {
	t.Run("файл не существует", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.yml")
		_, err := Load(path)
		if err == nil {
			t.Fatal("Load(missing) = nil, want error")
		}
		if !strings.Contains(err.Error(), path) {
			t.Errorf("ошибка = %q, want содержит путь %q", err.Error(), path)
		}
	})

	t.Run("невалидный YAML", func(t *testing.T) {
		path := writeFile(t, t.TempDir(), "release.yml", "release: [unclosed\n")

		_, err := Load(path)
		if err == nil {
			t.Fatal("Load(невалидный YAML) = nil, want error")
		}
		// Ошибка yaml с путём файла.
		if !strings.Contains(err.Error(), "манифест "+path) {
			t.Errorf("ошибка = %q, want содержит %q", err.Error(), "манифест "+path)
		}
		if !strings.Contains(err.Error(), "yaml") {
			t.Errorf("ошибка = %q, want ошибку парсинга yaml", err.Error())
		}
	})

	t.Run("невалидный шаблон", func(t *testing.T) {
		path := writeFile(t, t.TempDir(), "release.yml", "release: {{ unclosed\n")

		_, err := Load(path)
		if err == nil {
			t.Fatal("Load(невалидный шаблон) = nil, want error")
		}
		if !strings.Contains(err.Error(), "манифест "+path) {
			t.Errorf("ошибка = %q, want содержит %q", err.Error(), "манифест "+path)
		}
		if !strings.Contains(err.Error(), "template") {
			t.Errorf("ошибка = %q, want ошибку шаблона", err.Error())
		}
	})
}

func TestProjectName(t *testing.T) {
	cases := []struct {
		repo string
		want string
		err  bool // true — ожидается ошибка
	}{
		// SSH-форма: часть после последнего ':'.
		{repo: "git@host:aggredator/service-a.git", want: "aggredator/service-a"},
		{repo: "git@host:group/sub/project.git", want: "group/sub/project"},
		{repo: "git@host:aggredator/admin", want: "aggredator/admin"},
		// URL-форма: url.Parse, path без крайних '/'.
		{repo: "https://br.rnds.pro/aggredator/service-a.git", want: "aggredator/service-a"},
		{repo: "ssh://git@host/group/sub/project.git", want: "group/sub/project"},
		{repo: "https://host/group/sub/project", want: "group/sub/project"},
		// ".git" отбрасывается только как хвостовой суффикс.
		{repo: "git@host:group/my.gitrepo.git", want: "group/my.gitrepo"},
		// Мусор — ошибка.
		{repo: "", err: true},
		{repo: "git@host", err: true},
		{repo: "https://host/", err: true},
		{repo: "https://host", err: true},
		{repo: "junk", err: true},
	}
	for _, tc := range cases {
		t.Run(tc.repo, func(t *testing.T) {
			got, err := ProjectName(tc.repo)
			if tc.err {
				if err == nil {
					t.Fatalf("ProjectName(%q) = %q, want error", tc.repo, got)
				}
				if !strings.Contains(err.Error(), "не удалось определить проект GitLab") {
					t.Errorf("ошибка = %q, want %q", err.Error(), "не удалось определить проект GitLab")
				}
				return
			}
			if err != nil {
				t.Fatalf("ProjectName(%q): %v", tc.repo, err)
			}
			if got != tc.want {
				t.Errorf("ProjectName(%q) = %q, want %q", tc.repo, got, tc.want)
			}
		})
	}
}
