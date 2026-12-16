package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/RnD-Soft/retag/internal/registry"
	"github.com/RnD-Soft/retag/internal/release"
)

// fakeRegistryClient — фейк release.RegistryAPI: записывает вызовы Retag
// (и тип API, переданный в фабрику), возвращает образ с новым тегом и
// репозиторием по правилу promotion (спека 6.2: '/' → '-').
type fakeRegistryClient struct {
	calls []registryRetagCall // журнал вызовов Retag
	apis  []string            // типы API, переданные в фабрику
	err   error               // возвращается Retag; nil — успех
}

// registryRetagCall — зафиксированный вызов Retag.
type registryRetagCall struct {
	image      registry.Image
	newTag     string
	newProject string
}

// Проверка реализации интерфейса фейком (на этапе компиляции).
var _ release.RegistryAPI = (*fakeRegistryClient)(nil)

func (f *fakeRegistryClient) Retag(ctx context.Context, img registry.Image, newTag, newProject string) (registry.Image, error) {
	f.calls = append(f.calls, registryRetagCall{image: img, newTag: newTag, newProject: newProject})
	if f.err != nil {
		return registry.Image{}, f.err
	}
	repo := img.Repo
	if newProject != "" {
		repo = newProject + "/" + strings.ReplaceAll(img.Repo, "/", "-")
	}
	return registry.Image{Host: img.Host, Repo: repo, Tag: newTag}, nil
}

// stubRegistryClient подменяет фабрику клиентов реестра фейком;
// восстанавливается после теста.
func stubRegistryClient(t *testing.T, fake *fakeRegistryClient) {
	t.Helper()
	old := newRegistryClient
	newRegistryClient = func(api string) release.RegistryAPI {
		fake.apis = append(fake.apis, api)
		return fake
	}
	t.Cleanup(func() { newRegistryClient = old })
}

// TestDockerTagRetag проверяет, что разобранный образ, новый тег и
// проект попадают в Retag, и формат лога (спека 4.2).
func TestDockerTagRetag(t *testing.T) {
	fake := &fakeRegistryClient{}
	stubRegistryClient(t, fake)

	buf, err := runCommand(t, "docker", "tag",
		"--image=harbor.rnds.pro/aggredator/admin:1f86c981-qa",
		"--tag=v1.2.3")
	if err != nil {
		t.Fatalf("docker tag: %v", err)
	}

	if len(fake.calls) != 1 {
		t.Fatalf("вызовов Retag = %d, want 1", len(fake.calls))
	}
	call := fake.calls[0]
	if want := (registry.Image{Host: "harbor.rnds.pro", Repo: "aggredator/admin", Tag: "1f86c981-qa"}); call.image != want {
		t.Errorf("образ = %+v, want %+v", call.image, want)
	}
	if call.newTag != "v1.2.3" {
		t.Errorf("newTag = %q, want v1.2.3", call.newTag)
	}
	if call.newProject != "" {
		t.Errorf("newProject = %q, want пусто", call.newProject)
	}
	if len(fake.apis) != 1 || fake.apis[0] != "harbor" {
		t.Errorf("api = %v, want [harbor] (дефолт)", fake.apis)
	}

	// Лог (спека 4.2): значения From и To выровнены по одной колонке.
	for _, want := range []string{
		">>> Image harbor.rnds.pro/aggredator/admin",
		"From \x1b[33m[1f86c981-qa]: \x1b[0m harbor.rnds.pro/aggredator/admin:1f86c981-qa",
		"To   \x1b[33m[v1.2.3]:      \x1b[0m harbor.rnds.pro/aggredator/admin:v1.2.3",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("лог не содержит %q:\n%s", want, buf.String())
		}
	}
}

// TestDockerTagSuffix: суффикс добавляется к ИСХОДНОМУ тегу ДО
// ретеггирования (спека 4.2).
func TestDockerTagSuffix(t *testing.T) {
	fake := &fakeRegistryClient{}
	stubRegistryClient(t, fake)

	_, err := runCommand(t, "docker", "tag",
		"--image=harbor.rnds.pro/aggredator/admin:1f86c981-qa",
		"--tag=v1.2.3", "--suffix=stable")
	if err != nil {
		t.Fatalf("docker tag: %v", err)
	}

	if len(fake.calls) != 1 {
		t.Fatalf("вызовов Retag = %d, want 1", len(fake.calls))
	}
	if got := fake.calls[0].image.Tag; got != "1f86c981-qa-stable" {
		t.Errorf("тег исходного образа = %q, want 1f86c981-qa-stable", got)
	}
}

// TestDockerTagDefaultLatest: образ без тега → тег latest (спека 4.2).
func TestDockerTagDefaultLatest(t *testing.T) {
	fake := &fakeRegistryClient{}
	stubRegistryClient(t, fake)

	_, err := runCommand(t, "docker", "tag",
		"--image=harbor.rnds.pro/aggredator/admin",
		"--tag=v1.2.3")
	if err != nil {
		t.Fatalf("docker tag: %v", err)
	}

	if len(fake.calls) != 1 {
		t.Fatalf("вызовов Retag = %d, want 1", len(fake.calls))
	}
	if got := fake.calls[0].image.Tag; got != "latest" {
		t.Errorf("тег исходного образа = %q, want latest", got)
	}
}

// TestDockerTagProject: --project передаётся в Retag как целевой проект
// promotion (спека 4.2).
func TestDockerTagProject(t *testing.T) {
	fake := &fakeRegistryClient{}
	stubRegistryClient(t, fake)

	_, err := runCommand(t, "docker", "tag",
		"--image=harbor.rnds.pro/aggredator/consul:1.20.1",
		"--tag=1.20.1", "--project=aggrelease")
	if err != nil {
		t.Fatalf("docker tag: %v", err)
	}

	if len(fake.calls) != 1 {
		t.Fatalf("вызовов Retag = %d, want 1", len(fake.calls))
	}
	if got := fake.calls[0].newProject; got != "aggrelease" {
		t.Errorf("newProject = %q, want aggrelease", got)
	}
}

// TestDockerTagEnvRequired: env заменяет обязательность флагов --image
// и --tag (спека 8).
func TestDockerTagEnvRequired(t *testing.T) {
	t.Setenv("RETAG_DOCKER_TAG_IMAGE", "harbor.rnds.pro/aggredator/admin:1")
	t.Setenv("RETAG_DOCKER_TAG_TAG", "v2")

	fake := &fakeRegistryClient{}
	stubRegistryClient(t, fake)

	_, err := runCommand(t, "docker", "tag")
	if err != nil {
		t.Fatalf("docker tag: %v", err)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("вызовов Retag = %d, want 1", len(fake.calls))
	}
	if fake.calls[0].newTag != "v2" {
		t.Errorf("newTag = %q, want v2 (env)", fake.calls[0].newTag)
	}
}

// TestDockerTagRequired: обязательные опции --image/--tag без флага и
// без env дают понятные ошибки.
func TestDockerTagRequired(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "нет --image и env",
			args: []string{"docker", "tag", "--tag=v1"},
			want: "обязательна опция --image или переменная RETAG_DOCKER_TAG_IMAGE",
		},
		{
			name: "нет --tag и env",
			args: []string{"docker", "tag", "--image=harbor.rnds.pro/aggredator/admin"},
			want: "обязательна опция --tag или переменная RETAG_DOCKER_TAG_TAG",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := runCommand(t, tc.args...)
			if err == nil {
				t.Fatal("ошибка = nil, want понятная ошибка про обязательную опцию")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("ошибка = %q, want содержит %q", err.Error(), tc.want)
			}
		})
	}
}

// TestDockerTagInvalidImage: ошибка ParseImage возвращается как есть.
func TestDockerTagInvalidImage(t *testing.T) {
	fake := &fakeRegistryClient{}
	stubRegistryClient(t, fake)

	_, err := runCommand(t, "docker", "tag",
		"--image=noregistry/img", "--tag=v1")
	if err == nil {
		t.Fatal("ошибка = nil, want ошибка ParseImage")
	}
	if !strings.Contains(err.Error(), "образ должен включать реестр") {
		t.Errorf("ошибка = %q, want ошибка разбора образа", err.Error())
	}
	if len(fake.calls) != 0 {
		t.Errorf("вызовов Retag = %d, want 0", len(fake.calls))
	}
}

// TestDockerTagNoArgs: команда не принимает позиционных аргументов.
func TestDockerTagNoArgs(t *testing.T) {
	fake := &fakeRegistryClient{}
	stubRegistryClient(t, fake)

	_, err := runCommand(t, "docker", "tag", "extra")
	if err == nil {
		t.Fatal("ошибка = nil, want ошибка лишнего аргумента")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("ошибка = %q, want unknown command", err.Error())
	}
}

// TestBuildDockerTagOptions — табличный тест precedence опций docker
// tag (флаг > env > default) и разбора образа.
func TestBuildDockerTagOptions(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		args    []string
		want    dockerTagOptions
		wantErr string // непусто — ожидаемая подстрока ошибки
	}{
		{
			name: "дефолты: api=harbor, тег образа latest",
			args: []string{"--image=harbor.rnds.pro/aggredator/admin", "--tag=v1"},
			want: dockerTagOptions{
				image:  "harbor.rnds.pro/aggredator/admin",
				img:    registry.Image{Host: "harbor.rnds.pro", Repo: "aggredator/admin", Tag: "latest"},
				newTag: "v1",
				api:    "harbor",
			},
		},
		{
			name: "env перекрывает дефолты",
			env: map[string]string{
				"RETAG_DOCKER_TAG_API":     "v2api",
				"RETAG_DOCKER_TAG_PROJECT": "aggrelease",
				"RETAG_DOCKER_TAG_SUFFIX":  "stable",
			},
			args: []string{"--image=harbor.rnds.pro/aggredator/admin:0a4bfc5", "--tag=v1"},
			want: dockerTagOptions{
				image:   "harbor.rnds.pro/aggredator/admin:0a4bfc5",
				img:     registry.Image{Host: "harbor.rnds.pro", Repo: "aggredator/admin", Tag: "0a4bfc5-stable"},
				newTag:  "v1",
				project: "aggrelease",
				api:     "v2api",
				suffix:  "stable",
			},
		},
		{
			name: "флаг перекрывает env",
			env:  map[string]string{"RETAG_DOCKER_TAG_API": "v2api", "RETAG_DOCKER_TAG_SUFFIX": "stable"},
			args: []string{
				"--image=harbor.rnds.pro/aggredator/admin:0a4bfc5", "--tag=v1",
				"--api=harbor", "--suffix=qa",
			},
			want: dockerTagOptions{
				image:  "harbor.rnds.pro/aggredator/admin:0a4bfc5",
				img:    registry.Image{Host: "harbor.rnds.pro", Repo: "aggredator/admin", Tag: "0a4bfc5-qa"},
				newTag: "v1",
				api:    "harbor",
				suffix: "qa",
			},
		},
		{
			name: "суффикс применяется к тегу по умолчанию latest",
			args: []string{"--image=harbor.rnds.pro/aggredator/admin", "--tag=v1", "--suffix=stable"},
			want: dockerTagOptions{
				image:  "harbor.rnds.pro/aggredator/admin",
				img:    registry.Image{Host: "harbor.rnds.pro", Repo: "aggredator/admin", Tag: "latest-stable"},
				newTag: "v1",
				api:    "harbor",
				suffix: "stable",
			},
		},
		{
			name:    "обязательна опция --image",
			args:    []string{"--tag=v1"},
			wantErr: "RETAG_DOCKER_TAG_IMAGE",
		},
		{
			name:    "обязательна опция --tag",
			args:    []string{"--image=harbor.rnds.pro/aggredator/admin"},
			wantErr: "RETAG_DOCKER_TAG_TAG",
		},
		{
			name:    "невалидный образ",
			args:    []string{"--image=noregistry/img", "--tag=v1"},
			wantErr: "образ должен включать реестр",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cmd := newDockerTagCmd()
			if err := cmd.ParseFlags(tc.args); err != nil {
				t.Fatalf("ParseFlags: %v", err)
			}
			got, err := buildDockerTagOptions(cmd)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("ошибка = %v, want содержит %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("buildDockerTagOptions: %v", err)
			}
			if got != tc.want {
				t.Errorf("опции = %+v, want %+v", got, tc.want)
			}
		})
	}
}
