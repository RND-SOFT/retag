package cli

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// runCommand выполняет args против свежего дерева команд (то же дерево,
// что регистрируют init-функции пакета) и возвращает буфер вывода
// логгера и ошибку выполнения.
//
// Свежее дерево: конструкторы команд читают env-дефолты флагов на момент
// создания (t.Setenv действует), значения флагов не протекают между
// тестами. Приёмник логгера (logOut) подменяется буфером — PersistentPreRun
// корня создаёт логгер, пишущий в него.
func runCommand(t *testing.T, args ...string) (*bytes.Buffer, error) {
	t.Helper()

	buf := &bytes.Buffer{}
	oldOut := logOut
	logOut = buf
	t.Cleanup(func() { logOut = oldOut })

	root := newRootCmd()
	root.AddCommand(newRepoCmd(), newDockerCmd(), newReleaseCmd())
	root.SetArgs(args)
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)

	return buf, root.Execute()
}

// TestRootHelp проверяет help корневой команды (production-экземпляр
// rootCmd с зарегистрированными init-функциями подкомандами).
func TestRootHelp(t *testing.T) {
	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	rootCmd.SetErr(io.Discard)
	if err := rootCmd.Help(); err != nil {
		t.Fatalf("Help: %v", err)
	}

	out := buf.String()
	// Help-шаблон cobra печатает Long (Short — только при пустом Long).
	for _, want := range []string{
		"Usage:",
		"Retag — CLI-утилита для автоматизации тегирования и релизного процесса",
		"Available Commands:",
		"repo",
		"docker",
		"release",
		"version",
		"--dryrun",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("help корня не содержит %q:\n%s", want, out)
		}
	}
	// Автогенерируемая cobra-команда completion отключена (спека 3).
	if strings.Contains(out, "completion") {
		t.Errorf("help корня не должен содержать команду completion:\n%s", out)
	}
}

// TestCommandHelp проверяет, что у всех команд непустые Short/Long
// (и Example у листовых), help-вывод содержит Usage:, описание и секцию
// опций (в cobra v1.10 — "Flags:").
func TestCommandHelp(t *testing.T) {
	cases := []struct {
		name       string
		cmd        *cobra.Command
		hasExample bool // листовые команды: Example из спеки обязателен
		hasFlags   bool // локальные флаги → секция Flags:/Options:
	}{
		{"repo", newRepoCmd(), false, false},
		{"repo tag", newRepoTagCmd(), true, true},
		{"docker", newDockerCmd(), false, false},
		{"docker tag", newDockerTagCmd(), true, true},
		{"release", newReleaseCmd(), true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.cmd.Short == "" {
				t.Error("Short пуст")
			}
			if tc.cmd.Long == "" {
				t.Error("Long пуст")
			}
			if tc.hasExample && tc.cmd.Example == "" {
				t.Error("Example пуст")
			}

			var buf bytes.Buffer
			tc.cmd.SetOut(&buf)
			tc.cmd.SetErr(io.Discard)
			if err := tc.cmd.Help(); err != nil {
				t.Fatalf("Help: %v", err)
			}

			// Шаблон help печатает Long (или Short при пустом Long).
			wantBody := tc.cmd.Long
			if wantBody == "" {
				wantBody = tc.cmd.Short
			}
			out := buf.String()
			if !strings.Contains(out, "Usage:") {
				t.Errorf("help не содержит Usage:\n%s", out)
			}
			if !strings.Contains(out, wantBody) {
				t.Errorf("help не содержит описание:\n%s", out)
			}
			if tc.hasFlags && !strings.Contains(out, "Flags:") && !strings.Contains(out, "Options:") {
				t.Errorf("help не содержит секцию опций (Flags:/Options:):\n%s", out)
			}
			if tc.hasExample && !strings.Contains(out, "Examples:") {
				t.Errorf("help не содержит Examples:\n%s", out)
			}
		})
	}
}

// TestRootInitializesLogger проверяет, что PersistentPreRun корня
// инициализирует логгер ДО RunE подкоманды и что он пишет в logOut.
func TestRootInitializesLogger(t *testing.T) {
	fake := &fakeRepoTagClient{}
	stubRepoTagClient(t, fake)

	buf, err := runCommand(t, "repo", "tag", "g/p", "v1")
	if err != nil {
		t.Fatalf("repo tag: %v", err)
	}
	if logger == nil {
		t.Fatal("logger не инициализирован в PersistentPreRun корня")
	}
	if buf.Len() == 0 {
		t.Error("лог пуст: logger не пишет в подменённый вывод logOut")
	}
}

// TestVersionCommand проверяет команду version (вывод в out команды).
func TestVersionCommand(t *testing.T) {
	root := newRootCmd()
	root.AddCommand(newRepoCmd(), newDockerCmd(), newReleaseCmd())

	var buf bytes.Buffer
	root.SetArgs([]string{"version"})
	root.SetOut(&buf)
	root.SetErr(io.Discard)

	if err := root.Execute(); err != nil {
		t.Fatalf("version: %v", err)
	}
	if !strings.Contains(buf.String(), "retag version") {
		t.Errorf("вывод version не содержит строку версии:\n%s", buf.String())
	}
}

// TestGitlabEnvEndpointFallback: при отсутствующем GITLAB_API_ENDPOINT
// берётся CI_API_V4_URL (спека 7.1, fallback как в ruby-gitlab); явный
// GITLAB_API_ENDPOINT имеет приоритет.
func TestGitlabEnvEndpointFallback(t *testing.T) {
	cases := []struct {
		name       string
		endpoint   string
		ciEndpoint string
		want       string
	}{
		{
			name:       "fallback на CI_API_V4_URL",
			endpoint:   "",
			ciEndpoint: "https://ci.example/api/v4",
			want:       "https://ci.example/api/v4",
		},
		{
			name:       "GITLAB_API_ENDPOINT приоритетнее",
			endpoint:   "https://gitlab.example/api/v4",
			ciEndpoint: "https://ci.example/api/v4",
			want:       "https://gitlab.example/api/v4",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GITLAB_API_ENDPOINT", tc.endpoint)
			t.Setenv("CI_API_V4_URL", tc.ciEndpoint)
			t.Setenv("GITLAB_API_PRIVATE_TOKEN", "secret-token")

			endpoint, _, err := gitlabEnv()
			if err != nil {
				t.Fatalf("gitlabEnv: %v", err)
			}
			if endpoint != tc.want {
				t.Errorf("endpoint = %q, want %q", endpoint, tc.want)
			}
		})
	}
}

// TestCompletionCommandRemoved: автогенерируемая cobra-команда completion
// отключена — вызов завершается ошибкой «unknown command».
func TestCompletionCommandRemoved(t *testing.T) {
	_, err := runCommand(t, "completion", "bash")
	if err == nil {
		t.Fatal("ошибка = nil, want unknown command")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("ошибка = %q, want unknown command", err.Error())
	}
}

// TestDryRunFlagAccepted: глобальный флаг --dryrun наследуется
// подкомандами и разбирается без ошибок.
func TestDryRunFlagAccepted(t *testing.T) {
	fake := &fakeRepoTagClient{}
	stubRepoTagClient(t, fake)

	_, err := runCommand(t, "repo", "tag", "g/p", "v1", "--dryrun")
	if err != nil {
		t.Fatalf("repo tag --dryrun: %v", err)
	}
}

// TestDryRunWiring: флаг --dryrun доходит от CLI до реального клиента
// GitLab (фабрика не подменяется): POST создания тега НЕ выполняется,
// печатается DRY-RUN-строка, сценарий завершается успехом (спека 3).
func TestDryRunWiring(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("запрос %s %s не должен выполняться в dry-run", r.Method, r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("GITLAB_API_ENDPOINT", srv.URL)
	t.Setenv("GITLAB_API_PRIVATE_TOKEN", "secret-token")

	buf, err := runCommand(t, "repo", "tag", "g/p", "v1", "--dryrun")
	if err != nil {
		t.Fatalf("repo tag --dryrun: %v", err)
	}

	for _, want := range []string{
		"*** DRY-RUN: \x1b[36m\x1b[1mпробный запуск",
		"DRY-RUN: HTTP POST " + srv.URL + "/projects/g%2Fp/repository/tags",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("лог не содержит %q:\n%s", want, buf.String())
		}
	}
}
