package cli

import (
	"bytes"
	"io"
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
	} {
		if !strings.Contains(out, want) {
			t.Errorf("help корня не содержит %q:\n%s", want, out)
		}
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
