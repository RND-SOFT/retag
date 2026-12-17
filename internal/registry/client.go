package registry

import (
	"bytes"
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

// manifestType — Content-Type манифеста docker schema v2 (спека 11.2):
// фиксированный, работа с OCI-манифестами не заявлена.
const manifestType = "application/vnd.docker.distribution.manifest.v2+json"

// Client — клиент реестра (Docker Registry V2 + Harbor API v2.0, спека 6.1–6.2).
type Client struct {
	api    string                                  // тип API реестра; реализован только "harbor"
	http   *http.Client                            // HTTP-клиент с таймаутом
	auth   func(host string) (string, bool, error) // Basic-креденшл для хоста реестра
	logger *log.Logger                             // опциональный логгер HTTP-запросов (debug-уровень, --verbose)
	dryrun bool                                    // --dryrun: изменяющие запросы (не-GET) не выполняются, а печатаются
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

// New создаёт клиента; api — тип API реестра (спека: реализован только "harbor").
// http.Client с таймаутом 30 секунд. Auth-функция по умолчанию — LoadAuth
// (переопределяется в тестах).
func New(api string, opts ...Option) *Client {
	c := &Client{
		api:  api,
		http: &http.Client{Timeout: 30 * time.Second},
		auth: LoadAuth,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// GetManifest получает манифест образа (schema v2) и валидирует его (спека 6.1):
// JSON обязан содержать "layers", "config" или "manifests", иначе — ошибка
// с телом ответа (HTML-страница ошибки и т.п.).
func (c *Client) GetManifest(ctx context.Context, img Image) ([]byte, error) {
	url := "https://" + img.Host + "/v2/" + img.Repo + "/manifests/" + img.Tag

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", manifestType)
	if err := c.authorize(req, img.Host); err != nil {
		return nil, err
	}

	body, err := c.do(req)
	if err != nil {
		return nil, err
	}
	if err := validateManifest(img.Full(), body); err != nil {
		return nil, err
	}
	return body, nil
}

// PutManifest публикует манифест под новым тегом (raw passthrough — байты
// GetManifest без изменений; спека 6.1). Успех — HTTP 2xx.
func (c *Client) PutManifest(ctx context.Context, img Image, manifest []byte) error {
	url := "https://" + img.Host + "/v2/" + img.Repo + "/manifests/" + img.Tag

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(manifest))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", manifestType)
	if err := c.authorize(req, img.Host); err != nil {
		return err
	}

	_, err = c.do(req)
	return err
}

// Promote копирует артефакт в другой проект Harbor (спека 6.2):
// имя целевого репозитория — путь с '/' → '-'; from=<repo>:<tag>.
// Возвращает имя целевого репозитория ("<newproject>/<repo-flat>").
//
// При api != "harbor" возвращает ошибку без выполнения запроса (спека 11.1).
func (c *Client) Promote(ctx context.Context, img Image, newProject string) (string, error) {
	flat := flatRepo(img.Repo)
	if c.api != "harbor" {
		return "", promoteUnimplemented(img.Repo, newProject, flat, c.api)
	}

	// URL-экранирование сегментов пути и query (робастность: docker-рефы
	// легальны без экранирования, но проект может содержать спецсимволы).
	q := url.Values{}
	q.Set("from", img.Repo+":"+img.Tag)
	u := "https://" + img.Host + "/api/v2.0/projects/" + url.PathEscape(newProject) +
		"/repositories/" + url.PathEscape(flat) + "/artifacts?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	if err != nil {
		return "", err
	}
	if err := c.authorize(req, img.Host); err != nil {
		return "", err
	}

	if _, err := c.do(req); err != nil {
		return "", err
	}
	return newProject + "/" + flat, nil
}

// Retag — композиция (спека 6.1): Get (проверка существования) →
// Put (только если тег меняется) → Promote (только если целевой проект задан
// и отличается от текущего проекта образа — первого сегмента пути).
// Возвращает итоговый образ.
//
// Пустой newTag трактуется как сохранение текущего тега. Если запрошен
// promotion, а api != "harbor" — ошибка до выполнения запросов (спека 6.2).
func (c *Client) Retag(ctx context.Context, img Image, newTag, newProject string) (Image, error) {
	// Гейт типа API: promotion поддержан только для Harbor, проверяется до
	// выполнения каких-либо запросов (спека 6.2, 11.1).
	if newProject != "" && newProject != projectOf(img.Repo) && c.api != "harbor" {
		return Image{}, promoteUnimplemented(img.Repo, newProject, flatRepo(img.Repo), c.api)
	}

	manifest, err := c.GetManifest(ctx, img)
	if err != nil {
		return Image{}, err
	}

	result := img
	if newTag != "" && newTag != img.Tag {
		target := Image{Host: img.Host, Repo: img.Repo, Tag: newTag}
		if err := c.PutManifest(ctx, target, manifest); err != nil {
			return Image{}, err
		}
		result = target
	}

	if newProject != "" && newProject != projectOf(img.Repo) {
		repo, err := c.Promote(ctx, result, newProject)
		if err != nil {
			return Image{}, err
		}
		result = Image{Host: img.Host, Repo: repo, Tag: result.Tag}
	}
	return result, nil
}

// do выполняет запрос и возвращает тело ответа. Тело читается всегда, затем
// проверяется статус: не-2xx — *apierr.Error (спека 10).
// При WithLogger запрос логируется в debug-уровень (спека 9).
// В пробном режиме (спека 3) изменяющий запрос не выполняется: печатается
// DRY-RUN-строка и возвращается успех без обращения к реестру.
func (c *Client) do(req *http.Request) ([]byte, error) {
	if c.dryrun && req.Method != http.MethodGet {
		c.dryRun(req.Method, req.URL.String())
		return nil, nil
	}

	url := req.URL.String()

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if c.logger != nil {
		c.logger.Debugf("HTTP %s %s → %d", req.Method, url, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, apierr.New(req.Method, url, resp.StatusCode, string(body))
	}
	return body, nil
}

// authorize добавляет Basic-креденшл к запросу, если он найден в docker-конфиге
// (спека 7.2); значение используется без пересборки.
func (c *Client) authorize(req *http.Request, host string) error {
	basic, ok, err := c.auth(host)
	if err != nil {
		return fmt.Errorf("авторизация для %s: %w", host, err)
	}
	if ok {
		req.Header.Set("Authorization", "Basic "+basic)
	}
	return nil
}

// manifestFields — минимальная проверка манифеста (спека 6.1): достаточно
// наличия одного из полей layers/config/manifests, чтобы ответ считался
// манифестом образа или index/list.
type manifestFields struct {
	Layers    json.RawMessage `json:"layers"`
	Config    json.RawMessage `json:"config"`
	Manifests json.RawMessage `json:"manifests"`
}

// validateManifest проверяет, что тело ответа похоже на манифест образа
// (спека 6.1, 11.2): JSON с layers, config или manifests; иначе это, как
// правило, HTML-страница ошибки или сообщение реестра — ошибка с телом ответа.
func validateManifest(full string, body []byte) error {
	var m manifestFields
	if err := json.Unmarshal(body, &m); err != nil {
		return fmt.Errorf("invalid manifest for %s: %s", full, strings.TrimSpace(string(body)))
	}
	// present: поле есть и не null (json.RawMessage для null — непустой, но
	// это отсутствие манифестных данных).
	present := func(raw json.RawMessage) bool {
		return len(raw) > 0 && !bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
	}
	if !present(m.Layers) && !present(m.Config) && !present(m.Manifests) {
		return fmt.Errorf("invalid manifest for %s: %s", full, strings.TrimSpace(string(body)))
	}
	return nil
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

// flatRepo — имя целевого репозитория Harbor (спека 6.2): путь репозитория,
// в котором '/' заменены на '-': Harbor-репозиторий не содержит '/', иерархию
// кодируют дефисами.
func flatRepo(repo string) string {
	return strings.ReplaceAll(repo, "/", "-")
}

// projectOf — текущий проект образа: первый сегмент пути репозитория (спека 2).
func projectOf(repo string) string {
	if idx := strings.Index(repo, "/"); idx >= 0 {
		return repo[:idx]
	}
	return repo
}

// promoteUnimplemented — ошибка гейта promotion при api != "harbor" (спека 6.2).
func promoteUnimplemented(repo, newProject, flat, api string) error {
	return fmt.Errorf("unable to promote image %s -> %s with %q api: Unimplemented",
		repo, newProject+"/"+flat, api)
}
