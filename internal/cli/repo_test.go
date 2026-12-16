package cli

import (
	"context"
	"strings"
	"testing"
)

// fakeRepoTagClient — фейк repoTagAPI: журнал вызовов в порядке
// поступления (проверка «DeleteTag до CreateTag»), управляемая ошибка.
type fakeRepoTagClient struct {
	calls []repoTagCall // журнал вызовов API в порядке поступления
	err   error         // возвращается каждым вызовом; nil — успех
}

// repoTagCall — зафиксированный вызов API команды repo tag.
type repoTagCall struct {
	kind    string // "delete" | "create"
	project string
	tag     string
	ref     string
	message string
}

// Проверка реализации интерфейса фейком (на этапе компиляции).
var _ repoTagAPI = (*fakeRepoTagClient)(nil)

func (f *fakeRepoTagClient) CreateTag(ctx context.Context, project, tag, ref, message string) error {
	f.calls = append(f.calls, repoTagCall{kind: "create", project: project, tag: tag, ref: ref, message: message})
	return f.err
}

func (f *fakeRepoTagClient) DeleteTag(ctx context.Context, project, tag string) error {
	f.calls = append(f.calls, repoTagCall{kind: "delete", project: project, tag: tag})
	return f.err
}

// stubRepoTagClient подменяет фабрику клиентов команды repo tag фейком;
// восстанавливается после теста.
func stubRepoTagClient(t *testing.T, fake *fakeRepoTagClient) {
	t.Helper()
	old := newRepoTagClient
	newRepoTagClient = func() (repoTagAPI, error) { return fake, nil }
	t.Cleanup(func() { newRepoTagClient = old })
}

// TestRepoTagCreate проверяет, что аргументы и опции попадают в
// CreateTag, и формат лога (спека 4.1).
func TestRepoTagCreate(t *testing.T) {
	fake := &fakeRepoTagClient{}
	stubRepoTagClient(t, fake)

	buf, err := runCommand(t, "repo", "tag", "aggredator/service", "v1.2.3",
		"--ref=master", "--message=Release v1.2.3")
	if err != nil {
		t.Fatalf("repo tag: %v", err)
	}

	if len(fake.calls) != 1 {
		t.Fatalf("вызовов API = %d, want 1", len(fake.calls))
	}
	call := fake.calls[0]
	if call.kind != "create" {
		t.Errorf("вызов = %q, want create", call.kind)
	}
	if call.project != "aggredator/service" || call.tag != "v1.2.3" {
		t.Errorf("CreateTag project/tag = %q/%q, want aggredator/service, v1.2.3",
			call.project, call.tag)
	}
	if call.ref != "master" {
		t.Errorf("CreateTag ref = %q, want master", call.ref)
	}
	if call.message != "Release v1.2.3" {
		t.Errorf("CreateTag message = %q, want Release v1.2.3", call.message)
	}

	// Лог (спека 4.1): заголовок блока, строки From/To и результат.
	for _, want := range []string{
		">>> Repo aggredator/service",
		"From [\x1b[33mmaster\x1b[0m]:  aggredator/service@master",
		"To   [\x1b[33mv1.2.3\x1b[0m]:  aggredator/service@v1.2.3",
		"тег создан",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("лог не содержит %q:\n%s", want, buf.String())
		}
	}
}

// TestRepoTagForceDeletesBeforeCreate: --force удаляет существующий тег
// ДО создания нового (спека 4.1).
func TestRepoTagForceDeletesBeforeCreate(t *testing.T) {
	fake := &fakeRepoTagClient{}
	stubRepoTagClient(t, fake)

	buf, err := runCommand(t, "repo", "tag", "aggredator/service", "v1.2.3", "--force")
	if err != nil {
		t.Fatalf("repo tag --force: %v", err)
	}

	if len(fake.calls) != 2 {
		t.Fatalf("вызовов API = %d, want 2 (delete + create)", len(fake.calls))
	}
	if fake.calls[0].kind != "delete" || fake.calls[1].kind != "create" {
		t.Errorf("порядок вызовов = [%s, %s], want [delete, create]",
			fake.calls[0].kind, fake.calls[1].kind)
	}
	for _, want := range []string{
		"Deleting tag \x1b[33mv1.2.3\x1b[0m...",
		"Deleted tag \x1b[33mv1.2.3\x1b[0m",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("лог не содержит %q:\n%s", want, buf.String())
		}
	}
}

// TestRepoTagForceEnv: RETAG_REPO_TAG_FORCE=true включает удаление без
// флага (спека 8).
func TestRepoTagForceEnv(t *testing.T) {
	fake := &fakeRepoTagClient{}
	stubRepoTagClient(t, fake)
	t.Setenv("RETAG_REPO_TAG_FORCE", "true")

	_, err := runCommand(t, "repo", "tag", "g/p", "v1")
	if err != nil {
		t.Fatalf("repo tag: %v", err)
	}
	if len(fake.calls) != 2 || fake.calls[0].kind != "delete" {
		t.Errorf("вызовы = %+v, want delete перед create (env RETAG_REPO_TAG_FORCE)", fake.calls)
	}
}

// TestRepoTagEnvPrecedence: ref и message разрешаются по правилу
// флаг > env > default (спека 8).
func TestRepoTagEnvPrecedence(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		args    []string
		wantRef string
		wantMsg string
	}{
		{
			name:    "дефолт: ref=master, сообщение пусто",
			args:    []string{"repo", "tag", "g/p", "v1"},
			wantRef: "master",
		},
		{
			name:    "env перекрывает дефолт",
			env:     map[string]string{"RETAG_REPO_TAG_REF": "develop", "RETAG_REPO_TAG_MESSAGE": "из env"},
			args:    []string{"repo", "tag", "g/p", "v1"},
			wantRef: "develop",
			wantMsg: "из env",
		},
		{
			name:    "флаг перекрывает env",
			env:     map[string]string{"RETAG_REPO_TAG_REF": "develop", "RETAG_REPO_TAG_MESSAGE": "из env"},
			args:    []string{"repo", "tag", "g/p", "v1", "--ref=release", "--message=из флага"},
			wantRef: "release",
			wantMsg: "из флага",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			fake := &fakeRepoTagClient{}
			stubRepoTagClient(t, fake)

			_, err := runCommand(t, tc.args...)
			if err != nil {
				t.Fatalf("runCommand: %v", err)
			}
			if len(fake.calls) != 1 {
				t.Fatalf("вызовов API = %d, want 1", len(fake.calls))
			}
			if fake.calls[0].ref != tc.wantRef {
				t.Errorf("ref = %q, want %q", fake.calls[0].ref, tc.wantRef)
			}
			if fake.calls[0].message != tc.wantMsg {
				t.Errorf("message = %q, want %q", fake.calls[0].message, tc.wantMsg)
			}
		})
	}
}

// TestRepoTagMissingGitLabEnv: отсутствующие переменные GitLab дают
// понятные ошибки (спека 7.1). Фабрика НЕ подменяется.
func TestRepoTagMissingGitLabEnv(t *testing.T) {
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
			_, err := runCommand(t, "repo", "tag", "g/p", "v1")
			if err == nil {
				t.Fatal("ошибка = nil, want понятная ошибка про env")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("ошибка = %q, want содержит %q", err.Error(), tc.want)
			}
		})
	}
}

// TestRepoTagExactArgs: команда требует ровно 2 аргумента.
func TestRepoTagExactArgs(t *testing.T) {
	fake := &fakeRepoTagClient{}
	stubRepoTagClient(t, fake)

	_, err := runCommand(t, "repo", "tag", "only-project")
	if err == nil {
		t.Fatal("ошибка = nil, want ошибка числа аргументов")
	}
	if !strings.Contains(err.Error(), "2") {
		t.Errorf("ошибка = %q, want упоминание 2 аргументов", err.Error())
	}
	if len(fake.calls) != 0 {
		t.Errorf("вызовов API = %d, want 0", len(fake.calls))
	}
}

// TestBuildRepoTagOptions — табличный тест precedence опций repo tag
// (флаг > env > default; --force — флаг true ИЛИ env true).
func TestBuildRepoTagOptions(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		args []string
		want repoTagOptions
	}{
		{
			name: "дефолты: ref=master, message пуст, force=false",
			args: []string{"g/p", "v1"},
			want: repoTagOptions{project: "g/p", tag: "v1", ref: "master"},
		},
		{
			name: "env перекрывает дефолт",
			env:  map[string]string{"RETAG_REPO_TAG_REF": "develop", "RETAG_REPO_TAG_MESSAGE": "msg"},
			args: []string{"g/p", "v1"},
			want: repoTagOptions{project: "g/p", tag: "v1", ref: "develop", message: "msg"},
		},
		{
			name: "флаг перекрывает env",
			env:  map[string]string{"RETAG_REPO_TAG_REF": "develop"},
			args: []string{"g/p", "v1", "--ref=release"},
			want: repoTagOptions{project: "g/p", tag: "v1", ref: "release"},
		},
		{
			name: "force из env",
			env:  map[string]string{"RETAG_REPO_TAG_FORCE": "true"},
			args: []string{"g/p", "v1"},
			want: repoTagOptions{project: "g/p", tag: "v1", ref: "master", force: true},
		},
		{
			name: "force из флага",
			args: []string{"g/p", "v1", "--force"},
			want: repoTagOptions{project: "g/p", tag: "v1", ref: "master", force: true},
		},
		{
			name: "force: явный флаг false гасит env (precedence флаг > env)",
			env:  map[string]string{"RETAG_REPO_TAG_FORCE": "true"},
			args: []string{"g/p", "v1", "--force=false"},
			want: repoTagOptions{project: "g/p", tag: "v1", ref: "master", force: false},
		},
		{
			name: "force: env при отсутствии явного флага",
			env:  map[string]string{"RETAG_REPO_TAG_FORCE": "true"},
			args: []string{"g/p", "v1"},
			want: repoTagOptions{project: "g/p", tag: "v1", ref: "master", force: true},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cmd := newRepoTagCmd()
			if err := cmd.ParseFlags(tc.args); err != nil {
				t.Fatalf("ParseFlags: %v", err)
			}
			got, err := buildRepoTagOptions(cmd, cmd.Flags().Args())
			if err != nil {
				t.Fatalf("buildRepoTagOptions: %v", err)
			}
			if got != tc.want {
				t.Errorf("опции = %+v, want %+v", got, tc.want)
			}
		})
	}
}
