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
	if !slices.Equal(m.DefaultBranches, BranchList{"master"}) {
		t.Errorf("DefaultBranches = %v, want [master]", m.DefaultBranches)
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
		_ = os.Unsetenv("RETAG_MANIFEST_TEST_VAR")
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

// TestLoadDefaultBranches — формы поля default-branch (спека 5):
// скаляр с пробельными разделителями и YAML-список; порядок —
// приоритет; пустые значения сходятся к пустому списку; ошибка —
// только маппинг и не-скалярный элемент.
func TestLoadDefaultBranches(t *testing.T) {
	const svc = `
services:
  a:
    repo: git@h:g/a.git
    images: [r/i]
`
	t.Run("строка — ветки через пробел", func(t *testing.T) {
		path := writeFile(t, t.TempDir(), "release.yml", `release: v1
default-branch: "qa-latest stable-latest"
`+svc)
		m, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q): %v", path, err)
		}
		want := BranchList{"qa-latest", "stable-latest"}
		if !slices.Equal(m.DefaultBranches, want) {
			t.Errorf("DefaultBranches = %v, want %v", m.DefaultBranches, want)
		}
	})

	t.Run("строка — табы и кратные пробелы", func(t *testing.T) {
		path := writeFile(t, t.TempDir(), "release.yml", `release: v1
default-branch: "  qa-latest		stable-latest	"
`+svc)
		m, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q): %v", path, err)
		}
		want := BranchList{"qa-latest", "stable-latest"}
		if !slices.Equal(m.DefaultBranches, want) {
			t.Errorf("DefaultBranches = %v, want %v", m.DefaultBranches, want)
		}
	})

	t.Run("flow-список", func(t *testing.T) {
		path := writeFile(t, t.TempDir(), "release.yml", `release: v1
default-branch: ["qa-latest", "stable-latest"]
`+svc)
		m, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q): %v", path, err)
		}
		want := BranchList{"qa-latest", "stable-latest"}
		if !slices.Equal(m.DefaultBranches, want) {
			t.Errorf("DefaultBranches = %v, want %v", m.DefaultBranches, want)
		}
	})

	t.Run("block-список", func(t *testing.T) {
		path := writeFile(t, t.TempDir(), "release.yml", `release: v1
default-branch:
  - qa-latest
  - stable-latest
`+svc)
		m, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q): %v", path, err)
		}
		want := BranchList{"qa-latest", "stable-latest"}
		if !slices.Equal(m.DefaultBranches, want) {
			t.Errorf("DefaultBranches = %v, want %v", m.DefaultBranches, want)
		}
	})

	t.Run("пустые значения — пустой список", func(t *testing.T) {
		for name, value := range map[string]string{
			"ключ отсутствует":  "",
			"null-явный":        "default-branch: ~\n",
			"null-пустой":       "default-branch:\n",
			"пустая строка":     `default-branch: ""` + "\n",
			"whitespace-строка": `default-branch: "   "` + "\n",
			"пустой список":     "default-branch: []\n",
			"пустые элементы":   `default-branch: ["", "  "]` + "\n",
		} {
			t.Run(name, func(t *testing.T) {
				path := writeFile(t, t.TempDir(), "release.yml", "release: v1\n"+value+svc)
				m, err := Load(path)
				if err != nil {
					t.Fatalf("Load(%q): %v", path, err)
				}
				if len(m.DefaultBranches) != 0 {
					t.Errorf("DefaultBranches = %v, want пустой", m.DefaultBranches)
				}
			})
		}
	})

	t.Run("числоподобные скаляры — строки-кандидаты", func(t *testing.T) {
		for _, tc := range []struct {
			value string
			want  BranchList
		}{
			{value: "default-branch: 42\n", want: BranchList{"42"}},
			{value: "default-branch: 2.1\n", want: BranchList{"2.1"}},
			{value: "default-branch: true\n", want: BranchList{"true"}},
		} {
			t.Run(tc.value, func(t *testing.T) {
				path := writeFile(t, t.TempDir(), "release.yml", "release: v1\n"+tc.value+svc)
				m, err := Load(path)
				if err != nil {
					t.Fatalf("Load(%q): %v", path, err)
				}
				if !slices.Equal(m.DefaultBranches, tc.want) {
					t.Errorf("DefaultBranches = %v, want %v", m.DefaultBranches, tc.want)
				}
			})
		}
	})

	t.Run("маппинг — ошибка", func(t *testing.T) {
		path := writeFile(t, t.TempDir(), "release.yml", `release: v1
default-branch:
  qa: latest
`+svc)
		_, err := Load(path)
		if err == nil {
			t.Fatal("Load = nil, want error (маппинг не поддерживается)")
		}
		if !strings.Contains(err.Error(), "default-branch") {
			t.Errorf("ошибка = %q, want упоминание default-branch", err.Error())
		}
	})

	t.Run("не-скалярный элемент списка — ошибка", func(t *testing.T) {
		path := writeFile(t, t.TempDir(), "release.yml", `release: v1
default-branch: [[a, b]]
`+svc)
		_, err := Load(path)
		if err == nil {
			t.Fatal("Load = nil, want error (элемент списка не скаляр)")
		}
	})

	t.Run("ключ fallback-branch игнорируется", func(t *testing.T) {
		path := writeFile(t, t.TempDir(), "release.yml", `release: v1
fallback-branch: qa-latest
default-branch: master
`+svc)
		m, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q): %v", path, err)
		}
		want := BranchList{"master"}
		if !slices.Equal(m.DefaultBranches, want) {
			t.Errorf("DefaultBranches = %v, want %v", m.DefaultBranches, want)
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

func TestApplyBranchOverrides(t *testing.T) {
	path := writeFile(t, t.TempDir(), "release.yml", validYAML)
	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load(%q): %v", path, err)
	}

	err = m.ApplyBranchOverrides(map[string]string{
		"service-a": "9573fff4",
		"service-b": "12fe35ae",
	})
	if err != nil {
		t.Fatalf("ApplyBranchOverrides: %v", err)
	}
	if got := m.Services[0]; got.Name != "service-a" || got.Branch != "9573fff4" {
		t.Errorf("service-a = %+v, want Branch 9573fff4", got)
	}
	if got := m.Services[1]; got.Name != "service-b" || got.Branch != "12fe35ae" {
		t.Errorf("service-b = %+v, want Branch 12fe35ae (перекрыта явная release)", got)
	}
}

func TestApplyBranchOverridesUntouched(t *testing.T) {
	path := writeFile(t, t.TempDir(), "release.yml", `release: v1
default-branch: master

services:
  solo:
    repo: git@host:aggredator/solo.git
    images:
      - harbor.rnds.pro/aggredator/solo
  pinned:
    repo: git@host:aggredator/pinned.git
    branch: release
    images:
      - harbor.rnds.pro/aggredator/pinned
  third:
    repo: git@host:aggredator/third.git
    images:
      - harbor.rnds.pro/aggredator/third
`)
	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load(%q): %v", path, err)
	}

	err = m.ApplyBranchOverrides(map[string]string{"solo": "9573fff4"})
	if err != nil {
		t.Fatalf("ApplyBranchOverrides: %v", err)
	}
	if got := m.Services[0]; got.Name != "solo" || got.Branch != "9573fff4" {
		t.Errorf("solo = %+v, want Branch 9573fff4", got)
	}
	if got := m.Services[1]; got.Name != "pinned" || got.Branch != "release" {
		t.Errorf("pinned = %+v, want Branch release без изменений", got)
	}
	if got := m.Services[2]; got.Name != "third" || got.Branch != "" {
		t.Errorf("third = %+v, want пустая Branch без изменений", got)
	}
}

func TestApplyBranchOverridesUnknown(t *testing.T) {
	path := writeFile(t, t.TempDir(), "release.yml", validYAML)
	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load(%q): %v", path, err)
	}

	err = m.ApplyBranchOverrides(map[string]string{"ghost": "9573fff4"})
	if err == nil {
		t.Fatal("ApplyBranchOverrides = nil, want error")
	}
	if want := "переопределение ветки: сервис ghost не найден в манифесте"; !strings.Contains(err.Error(), want) {
		t.Errorf("ошибка = %q, want содержит %q", err.Error(), want)
	}
}

func TestApplyBranchOverridesDotLegacy(t *testing.T) {
	path := writeFile(t, t.TempDir(), "release.yml", `release: v1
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
	m, err := Load(path)
	if err != nil {
		t.Fatalf("Load(%q): %v", path, err)
	}
	if len(m.Services) != 1 {
		t.Fatalf("len(Services) = %d, want 1 (.legacy исключён)", len(m.Services))
	}

	err = m.ApplyBranchOverrides(map[string]string{".legacy": "9573fff4"})
	if err == nil {
		t.Fatal("ApplyBranchOverrides = nil, want error")
	}
	if want := "переопределение ветки: сервис .legacy не найден в манифесте"; !strings.Contains(err.Error(), want) {
		t.Errorf("ошибка = %q, want содержит %q", err.Error(), want)
	}
}
