// Пакет gitlab — тонкий клиент GitLab REST API v4 (спека, разделы 6.3, 6.4, 7.1).
// Заменяет вызовы git-бинарника: ревизии определяются через API commits,
// аннотированные теги разыменовывает сам GitLab.
package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/RnD-Soft/retag/internal/apierr"
	"github.com/RnD-Soft/retag/internal/log"
)

// httpTimeout — таймаут одного HTTP-запроса: CI-утилита не должна зависать.
const httpTimeout = 30 * time.Second

// shortRevisionLen — длина короткой ревизии (первые символы SHA, спека 6.3).
const shortRevisionLen = 8

// Client — тонкий клиент GitLab REST API v4.
type Client struct {
	endpoint string       // базовый URL API (GITLAB_API_ENDPOINT), без хвостового "/"
	token    string       // приватный токен (GITLAB_API_PRIVATE_TOKEN)
	http     *http.Client // переиспользуемый клиент с таймаутом
	logger   *log.Logger  // опциональный логгер HTTP-запросов (debug-уровень, --verbose)
	dryrun   bool         // --dryrun: изменяющие запросы (не-GET) не выполняются, а печатаются
}

// Option — настройка клиента.
type Option func(*Client)

// WithLogger включает логирование HTTP-запросов в debug-уровень логгера
// (спека, раздел 9: --verbose печатаёт выполняемые HTTP-запросы).
func WithLogger(lg *log.Logger) Option {
	return func(c *Client) { c.logger = lg }
}

// WithDryRun включает пробный режим (спека 3, --dryrun): изменяющие
// запросы (не-GET) не выполняются, а печатаются в лог; читающие (GET)
// выполняются как обычно.
func WithDryRun(enabled bool) Option {
	return func(c *Client) { c.dryrun = enabled }
}

// New создаёт клиента. endpoint — GITLAB_API_ENDPOINT либо CI_API_V4_URL
// (напр. https://br.rnds.pro/api/v4), нормализуется: без хвостового "/".
// token — GITLAB_API_PRIVATE_TOKEN. http.Client создаётся с таймаутом
// 30 секунд (CI-утилита не должна зависать).
func New(endpoint, token string, opts ...Option) *Client {
	c := &Client{
		endpoint: strings.TrimSuffix(endpoint, "/"),
		token:    token,
		http:     &http.Client{Timeout: httpTimeout},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Tag — существующий тег репозитория.
type Tag struct {
	Name     string
	CommitID string // полный SHA коммита, на который указывает тег
}

// Revision возвращает короткий SHA (8 символов) коммита, на который указывает ref
// (ветка, тег — в т.ч. аннотированный — или SHA). Эквивалент git ls-remote <branch>^{}:
// разыменование аннотированных тегов выполняет сам GitLab.
// Нет проекта или нет ref — ошибка *RevisionNotFoundError с текстом
// There is no '<ref>' revision at <project>; ProjectMissing различает случаи
// (нет проекта / нет ref) — сценарий release перебирает кандидатов
// default-branch только при не найденном ref (спека 6.3).
func (c *Client) Revision(ctx context.Context, project, ref string) (string, error) {
	q := url.Values{}
	q.Set("ref_name", ref)
	q.Set("per_page", "1")
	u := c.apiURL("projects", url.PathEscape(project), "repository", "commits") + "?" + q.Encode()

	status, body, err := c.do(ctx, http.MethodGet, u, nil, "")
	if err != nil {
		return "", err
	}
	// 404: нет проекта (404 Project Not Found) или нет ref (404 Ref Not Found) —
	// случаи различаются по телу ответа.
	if status == http.StatusNotFound {
		return "", &RevisionNotFoundError{
			Ref:            ref,
			Project:        project,
			ProjectMissing: strings.Contains(string(body), "404 Project Not Found"),
		}
	}
	if !isOK(status) {
		return "", apierr.New(http.MethodGet, u, status, string(body))
	}

	var commits []struct {
		ID string `json:"id"` // полный SHA коммита
	}
	if err := json.Unmarshal(body, &commits); err != nil {
		return "", fmt.Errorf("decode GitLab commits: %w", err)
	}
	if len(commits) == 0 || commits[0].ID == "" {
		return "", &RevisionNotFoundError{Ref: ref, Project: project}
	}
	return shortSHA(commits[0].ID), nil
}

// GetTag возвращает существующий тег; тега нет (HTTP 404) — (nil, nil).
// Идемпотентность тегов (спека 6.4) строится на этом.
func (c *Client) GetTag(ctx context.Context, project, tag string) (*Tag, error) {
	u := c.apiURL("projects", url.PathEscape(project), "repository", "tags", url.PathEscape(tag))

	status, body, err := c.do(ctx, http.MethodGet, u, nil, "")
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, nil
	}
	if !isOK(status) {
		return nil, apierr.New(http.MethodGet, u, status, string(body))
	}

	var payload struct {
		Name   string `json:"name"`
		Commit struct {
			ID string `json:"id"` // полный SHA коммита
		} `json:"commit"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode GitLab tag: %w", err)
	}
	return &Tag{Name: payload.Name, CommitID: payload.Commit.ID}, nil
}

// CreateTag создаёт тег tag на ref с сообщением message (пустое — без сообщения).
func (c *Client) CreateTag(ctx context.Context, project, tag, ref, message string) error {
	u := c.apiURL("projects", url.PathEscape(project), "repository", "tags")

	form := url.Values{}
	form.Set("tag_name", tag)
	form.Set("ref", ref)
	if message != "" {
		form.Set("message", message)
	}

	status, body, err := c.do(ctx, http.MethodPost, u,
		strings.NewReader(form.Encode()),
		"application/x-www-form-urlencoded")
	if err != nil {
		return err
	}
	if !isOK(status) {
		return apierr.New(http.MethodPost, u, status, string(body))
	}
	return nil
}

// DeleteTag удаляет тег; отсутствующий тег (HTTP 404) — НЕ ошибка
// (спека 4.1, --force: «тег не найден» игнорируется).
func (c *Client) DeleteTag(ctx context.Context, project, tag string) error {
	u := c.apiURL("projects", url.PathEscape(project), "repository", "tags", url.PathEscape(tag))

	status, body, err := c.do(ctx, http.MethodDelete, u, nil, "")
	if err != nil {
		return err
	}
	if status == http.StatusNotFound {
		return nil
	}
	if !isOK(status) {
		return apierr.New(http.MethodDelete, u, status, string(body))
	}
	return nil
}

// apiURL собирает URL запроса: <endpoint>/<сегмент>/<сегмент>...
// Сегменты с спецсимволами экранируются вызывающим кодом (url.PathEscape):
// путь проекта group/project → group%2Fproject, числовой ID проходит как есть.
func (c *Client) apiURL(segments ...string) string {
	return c.endpoint + "/" + strings.Join(segments, "/")
}

// do выполняет HTTP-запрос к GitLab API: ставит заголовок PRIVATE-TOKEN
// (спека 7.1), всегда дочитывает тело ответа до проверки статуса
// (спека 10: тело ответа — часть ошибки) и возвращает статус и тело.
// При WithLogger запрос логируется в debug-уровень (спека 9).
// В пробном режиме (спека 3) изменяющий запрос не выполняется: печатается
// DRY-RUN-строка и возвращается успех без обращения к API.
func (c *Client) do(ctx context.Context, method, u string, body io.Reader, contentType string) (int, []byte, error) {
	if c.dryrun && method != http.MethodGet {
		c.dryRun(method, u)
		return http.StatusOK, nil, nil
	}

	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return 0, nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("PRIVATE-TOKEN", c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if c.logger != nil {
		c.logger.Debugf("HTTP %s %s → %d", method, u, resp.StatusCode)
	}
	return resp.StatusCode, data, nil
}

// dryRun печатает пропускаемый в пробном режиме запрос (спека 3, 9):
// строка «DRY-RUN: HTTP <метод> <URL>» — info-уровень, приглушённый серый
// (формат отладочной строки HTTP-запроса без статуса ответа).
func (c *Client) dryRun(method, u string) {
	if c.logger == nil {
		return
	}
	c.logger.Infof("%s", c.logger.Gray("DRY-RUN: HTTP "+method+" "+u))
}

// RevisionNotFoundError — ошибка «ревизия не найдена» (спека 10): не найден
// проект GitLab (ProjectMissing) либо не найден ref при существующем проекте.
// Выделена типом, чтобы сценарий release мог отличить случаи: перебор
// применяется только при не найденном ref (спека 6.3). Текст ошибки — прежний.
type RevisionNotFoundError struct {
	Ref            string // запрошенный ref: ветка, тег или SHA
	Project        string // имя проекта GitLab
	ProjectMissing bool   // true — не найден сам проект; false — не найден ref
}

func (e *RevisionNotFoundError) Error() string {
	return fmt.Sprintf("There is no '%s' revision at %s", e.Ref, e.Project)
}

// shortSHA обрезает полный SHA до короткой ревизии (8 символов, спека 6.3).
func shortSHA(sha string) string {
	if len(sha) > shortRevisionLen {
		return sha[:shortRevisionLen]
	}
	return sha
}

// isOK сообщает, что код состояния относится к успешным (2xx).
func isOK(status int) bool {
	return status >= 200 && status < 300
}
