package gitlab

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RnD-Soft/retag/internal/apierr"
	"github.com/RnD-Soft/retag/internal/log"
)

// fullSHA — фейковый полный SHA коммита для ответов тестового сервера.
const fullSHA = "1f86c981deadbeefcafe1234567890abcdef1234"

// request — снимок параметров запроса, зафиксированных тестовым сервером.
type request struct {
	Method      string
	RawPath     string
	RawQuery    string
	Token       string
	ContentType string
	Body        string
}

// reqCapture потокобезопасно фиксирует параметры последнего запроса
// (обработчик httptest выполняется в отдельной горутине).
type reqCapture struct {
	mu  sync.Mutex
	req request
}

// record сохраняет параметры запроса; вызывается из обработчика сервера.
func (c *reqCapture) record(r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	c.mu.Lock()
	defer c.mu.Unlock()
	// RawPath берётся из EscapedPath, а не из Path: Go декодирует %2F,
	// а тесту нужен фактический путь запроса (group%2Fproject).
	c.req = request{
		Method:      r.Method,
		RawPath:     r.URL.EscapedPath(),
		RawQuery:    r.URL.RawQuery,
		Token:       r.Header.Get("PRIVATE-TOKEN"),
		ContentType: r.Header.Get("Content-Type"),
		Body:        string(body),
	}
}

// snapshot возвращает копию зафиксированного запроса.
func (c *reqCapture) snapshot() request {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.req
}

// newServer поднимает тестовый GitLab API: каждый входящий запрос фиксируется
// в rec, ответ генерирует функция respond. Возвращает клиента с endpoint = URL сервера.
func newServer(t *testing.T, rec *reqCapture, respond func(w http.ResponseWriter)) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		respond(w)
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, "secret-token")
}

func TestNew(t *testing.T) {
	c := New("https://br.rnds.pro/api/v4/", "secret-token")
	if c.endpoint != "https://br.rnds.pro/api/v4" {
		t.Errorf("endpoint = %q, want %q", c.endpoint, "https://br.rnds.pro/api/v4")
	}
	if c.token != "secret-token" {
		t.Errorf("token = %q, want %q", c.token, "secret-token")
	}
	if c.http == nil {
		t.Fatal("http client is nil")
	}
	if c.http.Timeout != 30*time.Second {
		t.Errorf("timeout = %v, want 30s", c.http.Timeout)
	}
}

func TestRevision(t *testing.T) {
	rec := &reqCapture{}
	client := newServer(t, rec, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `[{"id":%q,"short_id":"1f86c981"}]`, fullSHA)
	})

	rev, err := client.Revision(context.Background(), "aggredator/admin", "release/1.2")
	if err != nil {
		t.Fatalf("Revision() error: %v", err)
	}
	if want := "1f86c981"; rev != want {
		t.Errorf("Revision() = %q, want %q", rev, want)
	}

	req := rec.snapshot()
	if req.Token != "secret-token" {
		t.Errorf("PRIVATE-TOKEN = %q, want %q", req.Token, "secret-token")
	}
	if want := "/projects/aggredator%2Fadmin/repository/commits"; req.RawPath != want {
		t.Errorf("request path = %q, want %q", req.RawPath, want)
	}
	if !strings.Contains(req.RawQuery, "ref_name=release%2F1.2") {
		t.Errorf("query = %q, must contain %q", req.RawQuery, "ref_name=release%2F1.2")
	}
	if !strings.Contains(req.RawQuery, "per_page=1") {
		t.Errorf("query = %q, must contain per_page=1", req.RawQuery)
	}
}

func TestRevisionNumericProject(t *testing.T) {
	rec := &reqCapture{}
	client := newServer(t, rec, func(w http.ResponseWriter) {
		_, _ = fmt.Fprintf(w, `[{"id":%q}]`, fullSHA)
	})

	if _, err := client.Revision(context.Background(), "12345", "master"); err != nil {
		t.Fatalf("Revision() error: %v", err)
	}
	got := rec.snapshot().RawPath
	if want := "/projects/12345/repository/commits"; got != want {
		t.Errorf("request path = %q, want %q (числовой ID без экранирования)", got, want)
	}
}

func TestRevisionEmptyArray(t *testing.T) {
	client := newServer(t, &reqCapture{}, func(w http.ResponseWriter) {
		_, _ = fmt.Fprint(w, `[]`)
	})

	_, err := client.Revision(context.Background(), "aggredator/admin", "missing")
	if err == nil {
		t.Fatal("Revision() must fail on empty commit list")
	}
	want := `There is no 'missing' revision at aggredator/admin`
	if err.Error() != want {
		t.Errorf("Revision() error = %q, want %q", err.Error(), want)
	}
	// Пустой список коммитов при существующем проекте — не «проект не найден».
	var rnf *RevisionNotFoundError
	if !errors.As(err, &rnf) {
		t.Fatalf("Revision() error = %T, want *RevisionNotFoundError", err)
	}
	if rnf.ProjectMissing {
		t.Errorf("ProjectMissing = true, want false (пустой список коммитов)")
	}
}

func TestRevisionNotFound(t *testing.T) {
	client := newServer(t, &reqCapture{}, func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message":"404 Project Not Found"}`)
	})

	_, err := client.Revision(context.Background(), "aggredator/missing", "master")
	if err == nil {
		t.Fatal("Revision() must fail on 404")
	}
	want := `There is no 'master' revision at aggredator/missing`
	if err.Error() != want {
		t.Errorf("Revision() error = %q, want %q", err.Error(), want)
	}
	// Тело «404 Project Not Found» — не найден сам проект.
	var rnf *RevisionNotFoundError
	if !errors.As(err, &rnf) {
		t.Fatalf("Revision() error = %T, want *RevisionNotFoundError", err)
	}
	if !rnf.ProjectMissing {
		t.Errorf("ProjectMissing = false, want true (404 Project Not Found)")
	}
}

// TestRevisionRefNotFound: 404 с телом «404 Ref Not Found» — проект
// существует, не найден запрошенный ref (кандидаты default-branch
// только в этом случае, спека 6.3).
func TestRevisionRefNotFound(t *testing.T) {
	client := newServer(t, &reqCapture{}, func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message":"404 Ref Not Found"}`)
	})

	_, err := client.Revision(context.Background(), "aggredator/admin", "missing")
	if err == nil {
		t.Fatal("Revision() must fail on 404")
	}
	want := `There is no 'missing' revision at aggredator/admin`
	if err.Error() != want {
		t.Errorf("Revision() error = %q, want %q", err.Error(), want)
	}
	var rnf *RevisionNotFoundError
	if !errors.As(err, &rnf) {
		t.Fatalf("Revision() error = %T, want *RevisionNotFoundError", err)
	}
	if rnf.ProjectMissing {
		t.Errorf("ProjectMissing = true, want false (404 Ref Not Found)")
	}
}

func TestRevisionHTTPError(t *testing.T) {
	client := newServer(t, &reqCapture{}, func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = fmt.Fprint(w, `{"message":"500 Internal Server Error"}`)
	})

	_, err := client.Revision(context.Background(), "aggredator/admin", "master")
	if err == nil {
		t.Fatal("Revision() must fail on 500")
	}
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("Revision() error = %T, want *apierr.Error", err)
	}
	if apiErr.Status != http.StatusInternalServerError {
		t.Errorf("Status = %d, want %d", apiErr.Status, http.StatusInternalServerError)
	}
}

func TestGetTag(t *testing.T) {
	rec := &reqCapture{}
	client := newServer(t, rec, func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"name":"v1.2.3","commit":{"id":%q}}`, fullSHA)
	})

	tag, err := client.GetTag(context.Background(), "aggredator/admin", "v1.2.3")
	if err != nil {
		t.Fatalf("GetTag() error: %v", err)
	}
	if tag == nil {
		t.Fatal("GetTag() = nil tag, want existing tag")
	}
	if tag.Name != "v1.2.3" {
		t.Errorf("Name = %q, want %q", tag.Name, "v1.2.3")
	}
	if tag.CommitID != fullSHA {
		t.Errorf("CommitID = %q, want %q", tag.CommitID, fullSHA)
	}

	req := rec.snapshot()
	if req.Token != "secret-token" {
		t.Errorf("PRIVATE-TOKEN = %q, want %q", req.Token, "secret-token")
	}
	if want := "/projects/aggredator%2Fadmin/repository/tags/v1.2.3"; req.RawPath != want {
		t.Errorf("request path = %q, want %q", req.RawPath, want)
	}
}

func TestGetTagNotFound(t *testing.T) {
	client := newServer(t, &reqCapture{}, func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message":"404 Tag Not Found"}`)
	})

	tag, err := client.GetTag(context.Background(), "aggredator/admin", "missing")
	if err != nil {
		t.Fatalf("GetTag() error = %v, want nil (тега нет — не ошибка)", err)
	}
	if tag != nil {
		t.Errorf("GetTag() = %+v, want nil", tag)
	}
}

func TestCreateTag(t *testing.T) {
	rec := &reqCapture{}
	client := newServer(t, rec, func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprint(w, `{"name":"v1.2.3"}`)
	})

	const message = "Release v2026.11 at 2026-11-26T12:00:00+03:00"
	if err := client.CreateTag(context.Background(), "aggredator/admin", "v1.2.3", "release/1.2", message); err != nil {
		t.Fatalf("CreateTag() error: %v", err)
	}

	req := rec.snapshot()
	if req.Method != http.MethodPost {
		t.Errorf("method = %q, want %q", req.Method, http.MethodPost)
	}
	if req.ContentType != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type = %q, want application/x-www-form-urlencoded", req.ContentType)
	}
	if want := "/projects/aggredator%2Fadmin/repository/tags"; req.RawPath != want {
		t.Errorf("request path = %q, want %q", req.RawPath, want)
	}
	if req.Token != "secret-token" {
		t.Errorf("PRIVATE-TOKEN = %q, want %q", req.Token, "secret-token")
	}

	form, err := url.ParseQuery(req.Body)
	if err != nil {
		t.Fatalf("ParseQuery(body) error: %v (body = %q)", err, req.Body)
	}
	if form.Get("tag_name") != "v1.2.3" {
		t.Errorf("tag_name = %q, want %q", form.Get("tag_name"), "v1.2.3")
	}
	if form.Get("ref") != "release/1.2" {
		t.Errorf("ref = %q, want %q", form.Get("ref"), "release/1.2")
	}
	if form.Get("message") != message {
		t.Errorf("message = %q, want %q", form.Get("message"), message)
	}
}

func TestCreateTagWithoutMessage(t *testing.T) {
	rec := &reqCapture{}
	client := newServer(t, rec, func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprint(w, `{"name":"v1.0.0"}`)
	})

	if err := client.CreateTag(context.Background(), "aggredator/admin", "v1.0.0", "master", ""); err != nil {
		t.Fatalf("CreateTag() error: %v", err)
	}

	form, err := url.ParseQuery(rec.snapshot().Body)
	if err != nil {
		t.Fatalf("ParseQuery(body) error: %v", err)
	}
	if _, ok := form["message"]; ok {
		t.Errorf("form must not contain message if it is empty: %q", rec.snapshot().Body)
	}
}

func TestCreateTagError(t *testing.T) {
	client := newServer(t, &reqCapture{}, func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprint(w, `{"message":"Tag already exists"}`)
	})

	err := client.CreateTag(context.Background(), "aggredator/admin", "v1.2.3", "master", "")
	if err == nil {
		t.Fatal("CreateTag() must fail on 400")
	}
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("CreateTag() error = %T, want *apierr.Error", err)
	}
	if apiErr.Method != http.MethodPost {
		t.Errorf("Method = %q, want %q", apiErr.Method, http.MethodPost)
	}
	if apiErr.Status != http.StatusBadRequest {
		t.Errorf("Status = %d, want %d", apiErr.Status, http.StatusBadRequest)
	}
	if want := `{"message":"Tag already exists"}`; apiErr.Body != want {
		t.Errorf("Body = %q, want %q", apiErr.Body, want)
	}
}

func TestDeleteTag(t *testing.T) {
	rec := &reqCapture{}
	client := newServer(t, rec, func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusNoContent)
	})

	if err := client.DeleteTag(context.Background(), "aggredator/admin", "v1.2.3"); err != nil {
		t.Fatalf("DeleteTag() error: %v", err)
	}

	req := rec.snapshot()
	if req.Method != http.MethodDelete {
		t.Errorf("method = %q, want %q", req.Method, http.MethodDelete)
	}
	if want := "/projects/aggredator%2Fadmin/repository/tags/v1.2.3"; req.RawPath != want {
		t.Errorf("request path = %q, want %q", req.RawPath, want)
	}
	if req.Token != "secret-token" {
		t.Errorf("PRIVATE-TOKEN = %q, want %q", req.Token, "secret-token")
	}
}

func TestDeleteTagNotFound(t *testing.T) {
	client := newServer(t, &reqCapture{}, func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message":"404 Tag Not Found"}`)
	})

	// Отсутствующий тег — не ошибка (спека 4.1, --force).
	if err := client.DeleteTag(context.Background(), "aggredator/admin", "missing"); err != nil {
		t.Errorf("DeleteTag() error = %v, want nil (тега нет — не ошибка)", err)
	}
}

func TestDeleteTagError(t *testing.T) {
	client := newServer(t, &reqCapture{}, func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = fmt.Fprint(w, "boom")
	})

	err := client.DeleteTag(context.Background(), "aggredator/admin", "v1.2.3")
	if err == nil {
		t.Fatal("DeleteTag() must fail on 500")
	}
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("DeleteTag() error = %T, want *apierr.Error", err)
	}
	if apiErr.Method != http.MethodDelete {
		t.Errorf("Method = %q, want %q", apiErr.Method, http.MethodDelete)
	}
	if apiErr.Status != http.StatusInternalServerError {
		t.Errorf("Status = %d, want %d", apiErr.Status, http.StatusInternalServerError)
	}
	if apiErr.Body != "boom" {
		t.Errorf("Body = %q, want %q", apiErr.Body, "boom")
	}
}

func TestContextCanceled(t *testing.T) {
	rec := &reqCapture{}
	client := newServer(t, rec, func(w http.ResponseWriter) {
		_, _ = fmt.Fprintf(w, `[{"id":%q}]`, fullSHA)
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := client.Revision(ctx, "aggredator/admin", "master")
	if err == nil {
		t.Fatal("Revision() must fail with cancelled context")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Revision() error = %v, want context.Canceled", err)
	}
	if req := rec.snapshot(); req.Method != "" {
		t.Errorf("request must not reach server, got %s %s", req.Method, req.RawPath)
	}
}

// TestWithLogger проверяет логирование HTTP-запросов в debug-уровень
// (спека 9: --verbose печатаёт выполняемые HTTP-запросы).
func TestWithLogger(t *testing.T) {
	var buf bytes.Buffer
	lg := log.New(&buf, true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[{"id":"1f86c9810000000000000000000000000000000"}]`))
	}))
	defer srv.Close()

	c := New(srv.URL, "token", WithLogger(lg))
	if _, err := c.Revision(context.Background(), "group/project", "master"); err != nil {
		t.Fatalf("Revision: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "HTTP GET") || !strings.Contains(out, "→ 200") {
		t.Errorf("debug log must contain HTTP request line, got: %q", out)
	}
}

// TestDryRun: GET выполняется и возвращает реальные данные, изменяющие
// запросы (POST/DELETE) не выполняются, а печатаются DRY-RUN-строкой;
// вызовы завершаются успехом (спека 3).
func TestDryRun(t *testing.T) {
	rec := &reqCapture{}
	var buf bytes.Buffer
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("запрос %s %s не должен выполняться в dry-run", r.Method, r.URL.Path)
		}
		rec.record(r)
		_, _ = fmt.Fprintf(w, `[{"id":%q,"short_id":"1f86c981"}]`, fullSHA)
	}))
	t.Cleanup(srv.Close)

	c := New(srv.URL, "secret-token", WithDryRun(true), WithLogger(log.New(&buf, false)))

	if _, err := c.Revision(context.Background(), "g/p", "master"); err != nil {
		t.Fatalf("Revision (GET) в dry-run: %v", err)
	}
	if req := rec.snapshot(); req.Method != http.MethodGet {
		t.Errorf("к серверу дошёл %s, want GET", req.Method)
	}

	if err := c.CreateTag(context.Background(), "g/p", "v1", "1f86c981", "msg"); err != nil {
		t.Fatalf("CreateTag в dry-run: %v", err)
	}
	if err := c.DeleteTag(context.Background(), "g/p", "v1"); err != nil {
		t.Fatalf("DeleteTag в dry-run: %v", err)
	}
	if req := rec.snapshot(); req.Method != http.MethodGet {
		t.Errorf("после dry-run последний запрос = %s, want GET (мутации не выполнялись)", req.Method)
	}

	for _, want := range []string{
		"DRY-RUN: HTTP POST " + srv.URL + "/projects/g%2Fp/repository/tags",
		"DRY-RUN: HTTP DELETE " + srv.URL + "/projects/g%2Fp/repository/tags/v1",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("лог dry-run не содержит %q:\n%s", want, buf.String())
		}
	}
}
