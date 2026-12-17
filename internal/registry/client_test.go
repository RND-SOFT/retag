package registry

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RnD-Soft/retag/internal/apierr"
	"github.com/RnD-Soft/retag/internal/log"
)

// validManifest — манифест schema v2 с полями config и layers.
const validManifest = `{"schemaVersion":2,"mediaType":"application/vnd.docker.distribution.manifest.v2+json","config":{"mediaType":"application/vnd.docker.container.image.v1+json","size":1470,"digest":"sha256:57a2a3b0"},"layers":[{"mediaType":"application/vnd.docker.image.rootfs.diff.tar.gzip","size":32,"digest":"sha256:9f8e7d6"}]}`

// callLog — журнал запросов fake-сервера ("METHOD path"), потокобезопасный.
type callLog struct {
	mu    sync.Mutex
	calls []string
}

func (l *callLog) add(r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, r.Method+" "+r.URL.Path)
}

func (l *callLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.calls)
}

// newTestClient поднимает fake-реестр (TLS — как прод: клиент ходит только по
// https) и клиента, смотрящего на него. Auth по умолчанию анонимный,
// переопределяется тестом.
func newTestClient(t *testing.T, api string, h http.Handler) (*Client, Image) {
	t.Helper()

	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)

	c := New(api)
	c.http = srv.Client()
	c.auth = func(string) (string, bool, error) { return "", false, nil }

	img := Image{Host: strings.TrimPrefix(srv.URL, "https://"), Repo: "aggredator/admin", Tag: "old"}
	return c, img
}

func TestNew(t *testing.T) {
	c := New("harbor")
	if c.api != "harbor" {
		t.Errorf("api = %q, want %q", c.api, "harbor")
	}
	if c.http.Timeout != 30*time.Second {
		t.Errorf("Timeout = %v, want 30s", c.http.Timeout)
	}
	if c.auth == nil {
		t.Error("auth не задан: по умолчанию LoadAuth")
	}
}

func TestGetManifest(t *testing.T) {
	var gotPath, gotAccept, gotAuth string
	c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAccept = r.Header.Get("Accept")
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(validManifest))
	}))
	c.auth = func(string) (string, bool, error) { return "dXNlcjpwYXNzd29yZA==", true, nil }

	body, err := c.GetManifest(context.Background(), img)
	if err != nil {
		t.Fatalf("GetManifest: %v", err)
	}
	if string(body) != validManifest {
		t.Errorf("тело манифеста = %q, want исходное", body)
	}
	if want := "/v2/aggredator/admin/manifests/old"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}
	if gotAccept != manifestType {
		t.Errorf("Accept = %q, want %q", gotAccept, manifestType)
	}
	if want := "Basic dXNlcjpwYXNzd29yZA=="; gotAuth != want {
		t.Errorf("Authorization = %q, want %q", gotAuth, want)
	}
}

func TestGetManifestAnonymous(t *testing.T) {
	var gotAuth string
	c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(validManifest))
	}))

	if _, err := c.GetManifest(context.Background(), img); err != nil {
		t.Fatalf("GetManifest: %v", err)
	}
	if gotAuth != "" {
		t.Errorf("Authorization = %q, want пусто (анонимный доступ)", gotAuth)
	}
}

func TestGetManifestAuthError(t *testing.T) {
	c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("запрос не должен выполняться при ошибке auth-функции")
	}))
	c.auth = func(string) (string, bool, error) { return "", false, errors.New("нет конфига") }

	if _, err := c.GetManifest(context.Background(), img); err == nil {
		t.Fatal("GetManifest: want error, got nil")
	}
}

func TestGetManifestInvalid(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"html-страница", "<html><body>502 Bad Gateway</body></html>"},
		{"json без полей манифеста", `{"errors":[{"code":"NAME_UNKNOWN","message":"repository name not known to registry"}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}))

			_, err := c.GetManifest(context.Background(), img)
			if err == nil {
				t.Fatal("GetManifest: want error, got nil")
			}
			if !strings.Contains(err.Error(), "invalid manifest for "+img.Full()) {
				t.Errorf("error = %q, want contains %q", err.Error(), "invalid manifest for "+img.Full())
			}
			if want := strings.TrimSpace(tc.body); !strings.Contains(err.Error(), want) {
				t.Errorf("error = %q, want contains тело ответа %q", err.Error(), want)
			}
		})
	}
}

func TestGetManifestHTTPError(t *testing.T) {
	const body = `{"errors":[{"code":"NAME_UNKNOWN","message":"repository name not known to registry"}]}`
	c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(body))
	}))

	_, err := c.GetManifest(context.Background(), img)
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("GetManifest: want *apierr.Error, got %T: %v", err, err)
	}
	if apiErr.Method != http.MethodGet {
		t.Errorf("Method = %q, want GET", apiErr.Method)
	}
	if apiErr.Status != http.StatusNotFound {
		t.Errorf("Status = %d, want 404", apiErr.Status)
	}
	if !strings.Contains(apiErr.Body, "NAME_UNKNOWN") {
		t.Errorf("Body = %q, want contains NAME_UNKNOWN", apiErr.Body)
	}
}

func TestPutManifest(t *testing.T) {
	var gotMethod, gotPath, gotType, gotAuth, gotBody string
	c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotType = r.Header.Get("Content-Type")
		gotAuth = r.Header.Get("Authorization")
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("чтение тела запроса: %v", err)
		}
		gotBody = string(b)
		w.WriteHeader(http.StatusCreated)
	}))
	c.auth = func(string) (string, bool, error) { return "dXNlcjpwYXNzd29yZA==", true, nil }

	img.Tag = "v1.2.3"
	if err := c.PutManifest(context.Background(), img, []byte(validManifest)); err != nil {
		t.Fatalf("PutManifest: %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Errorf("метод = %q, want PUT", gotMethod)
	}
	if want := "/v2/aggredator/admin/manifests/v1.2.3"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}
	if gotType != manifestType {
		t.Errorf("Content-Type = %q, want %q", gotType, manifestType)
	}
	if gotBody != validManifest {
		t.Errorf("тело запроса = %q, want манифест байт-в-байт (raw passthrough)", gotBody)
	}
	if want := "Basic dXNlcjpwYXNzd29yZA=="; gotAuth != want {
		t.Errorf("Authorization = %q, want %q", gotAuth, want)
	}
}

func TestPutManifestHTTPError(t *testing.T) {
	const body = `{"errors":[{"code":"MANIFEST_INVALID","message":"manifest invalid"}]}`
	c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(body))
	}))

	img.Tag = "v1.2.3"
	err := c.PutManifest(context.Background(), img, []byte(validManifest))
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("PutManifest: want *apierr.Error, got %T: %v", err, err)
	}
	if apiErr.Status != http.StatusBadRequest {
		t.Errorf("Status = %d, want 400", apiErr.Status)
	}
	if !strings.Contains(apiErr.Body, "MANIFEST_INVALID") {
		t.Errorf("Body = %q, want contains MANIFEST_INVALID", apiErr.Body)
	}
}

func TestPromote(t *testing.T) {
	var gotMethod, gotPath, gotQuery string
	c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotQuery = r.URL.Query().Get("from")
		w.WriteHeader(http.StatusCreated)
	}))

	repo, err := c.Promote(context.Background(), img, "newproj")
	if err != nil {
		t.Fatalf("Promote: %v", err)
	}
	if repo != "newproj/aggredator-admin" {
		t.Errorf("repo = %q, want %q", repo, "newproj/aggredator-admin")
	}
	if gotMethod != http.MethodPost {
		t.Errorf("метод = %q, want POST", gotMethod)
	}
	if want := "/api/v2.0/projects/newproj/repositories/aggredator-admin/artifacts"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}
	if want := "aggredator/admin:old"; gotQuery != want {
		t.Errorf("query = %q, want %q", gotQuery, want)
	}
}

func TestPromoteUnimplemented(t *testing.T) {
	log := &callLog{}
	c, img := newTestClient(t, "docker", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		w.WriteHeader(http.StatusNotImplemented)
	}))

	_, err := c.Promote(context.Background(), img, "newproj")
	want := `unable to promote image aggredator/admin -> newproj/aggredator-admin with "docker" api: Unimplemented`
	if err == nil {
		t.Fatal("Promote: want error, got nil")
	}
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
	if calls := log.snapshot(); len(calls) != 0 {
		t.Errorf("запросов быть не должно, были: %v", calls)
	}
}

func TestRetagFull(t *testing.T) {
	log := &callLog{}
	var putBody, promoteQuery string
	c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		switch r.Method + " " + r.URL.Path {
		case "GET /v2/aggredator/admin/manifests/old":
			_, _ = w.Write([]byte(validManifest))
		case "PUT /v2/aggredator/admin/manifests/v1.2.3":
			b, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("чтение тела запроса: %v", err)
			}
			putBody = string(b)
			w.WriteHeader(http.StatusCreated)
		case "POST /api/v2.0/projects/aggrelease/repositories/aggredator-admin/artifacts":
			promoteQuery = r.URL.Query().Get("from")
			w.WriteHeader(http.StatusCreated)
		default:
			t.Errorf("неожидаемый запрос: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	got, err := c.Retag(context.Background(), img, "v1.2.3", "aggrelease")
	if err != nil {
		t.Fatalf("Retag: %v", err)
	}
	want := Image{Host: img.Host, Repo: "aggrelease/aggredator-admin", Tag: "v1.2.3"}
	if got != want {
		t.Errorf("Retag = %+v, want %+v", got, want)
	}
	if putBody != validManifest {
		t.Errorf("PUT-тело = %q, want манифест байт-в-байт (raw passthrough)", putBody)
	}
	if want := "aggredator/admin:v1.2.3"; promoteQuery != want {
		t.Errorf("from = %q, want %q (новый тег)", promoteQuery, want)
	}
	wantCalls := []string{
		"GET /v2/aggredator/admin/manifests/old",
		"PUT /v2/aggredator/admin/manifests/v1.2.3",
		"POST /api/v2.0/projects/aggrelease/repositories/aggredator-admin/artifacts",
	}
	if calls := log.snapshot(); !slices.Equal(calls, wantCalls) {
		t.Errorf("порядок вызовов = %v, want %v", calls, wantCalls)
	}
}

func TestRetagSameTagSkipsPut(t *testing.T) {
	log := &callLog{}
	c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(validManifest))
			return
		}
		t.Errorf("неожидаемый запрос: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))

	got, err := c.Retag(context.Background(), img, "old", "")
	if err != nil {
		t.Fatalf("Retag: %v", err)
	}
	if got != img {
		t.Errorf("Retag = %+v, want %+v", got, img)
	}
	if calls := log.snapshot(); len(calls) != 1 || calls[0] != "GET /v2/aggredator/admin/manifests/old" {
		t.Errorf("вызовы = %v, want только GET (тег не меняется)", calls)
	}
}

func TestRetagSameTagPromotes(t *testing.T) {
	log := &callLog{}
	var promoteQuery string
	c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(validManifest))
		case http.MethodPost:
			promoteQuery = r.URL.Query().Get("from")
			w.WriteHeader(http.StatusCreated)
		default:
			t.Errorf("неожидаемый запрос: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))

	got, err := c.Retag(context.Background(), img, "old", "aggrelease")
	if err != nil {
		t.Fatalf("Retag: %v", err)
	}
	want := Image{Host: img.Host, Repo: "aggrelease/aggredator-admin", Tag: "old"}
	if got != want {
		t.Errorf("Retag = %+v, want %+v", got, want)
	}
	if want := "aggredator/admin:old"; promoteQuery != want {
		t.Errorf("from = %q, want %q (тег не менялся)", promoteQuery, want)
	}
	wantCalls := []string{
		"GET /v2/aggredator/admin/manifests/old",
		"POST /api/v2.0/projects/aggrelease/repositories/aggredator-admin/artifacts",
	}
	if calls := log.snapshot(); !slices.Equal(calls, wantCalls) {
		t.Errorf("вызовы = %v, want %v (PUT пропущен)", calls, wantCalls)
	}
}

// TestRetagSameProjectSkipsPromote: целевой проект равен текущему — POST нет.
func TestRetagSameProjectSkipsPromote(t *testing.T) {
	log := &callLog{}
	c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(validManifest))
		case http.MethodPut:
			w.WriteHeader(http.StatusCreated)
		default:
			t.Errorf("неожидаемый запрос: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))

	// aggredator — текущий проект образа: promotion не выполняется.
	got, err := c.Retag(context.Background(), img, "v1.2.3", "aggredator")
	if err != nil {
		t.Fatalf("Retag: %v", err)
	}
	want := Image{Host: img.Host, Repo: "aggredator/admin", Tag: "v1.2.3"}
	if got != want {
		t.Errorf("Retag = %+v, want %+v", got, want)
	}
	wantCalls := []string{
		"GET /v2/aggredator/admin/manifests/old",
		"PUT /v2/aggredator/admin/manifests/v1.2.3",
	}
	if calls := log.snapshot(); !slices.Equal(calls, wantCalls) {
		t.Errorf("вызовы = %v, want %v (POST не выполняется)", calls, wantCalls)
	}
}

func TestRetagUnimplemented(t *testing.T) {
	log := &callLog{}
	c, img := newTestClient(t, "docker", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		w.WriteHeader(http.StatusNotImplemented)
	}))

	_, err := c.Retag(context.Background(), img, "v1.2.3", "aggrelease")
	want := `unable to promote image aggredator/admin -> aggrelease/aggredator-admin with "docker" api: Unimplemented`
	if err == nil {
		t.Fatal("Retag: want error, got nil")
	}
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
	if calls := log.snapshot(); len(calls) != 0 {
		t.Errorf("запросов быть не должно, были: %v", calls)
	}
}

func TestRetagGetFails(t *testing.T) {
	log := &callLog{}
	c, img := newTestClient(t, "harbor", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errors":[{"code":"NAME_UNKNOWN"}]}`))
	}))

	_, err := c.Retag(context.Background(), img, "v1.2.3", "aggrelease")
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("Retag: want *apierr.Error, got %T: %v", err, err)
	}
	if apiErr.Status != http.StatusNotFound {
		t.Errorf("Status = %d, want 404", apiErr.Status)
	}
	if calls := log.snapshot(); len(calls) != 1 {
		t.Errorf("после ошибки GET продолжения быть не должно, вызовы: %v", calls)
	}
}

// TestWithLogger проверяет логирование HTTP-запросов в debug-уровень
// (спека 9: --verbose печатаёт выполняемые HTTP-запросы).
func TestWithLogger(t *testing.T) {
	var buf bytes.Buffer
	lg := log.New(&buf, true)

	host := ""
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(validManifest))
	}))
	defer srv.Close()
	host = strings.TrimPrefix(srv.URL, "https://")

	c := New("harbor", WithLogger(lg))
	c.http = srv.Client()

	img := Image{Host: host, Repo: "aggredator/admin", Tag: "1f86c981"}
	if _, err := c.GetManifest(context.Background(), img); err != nil {
		t.Fatalf("GetManifest: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "HTTP GET") || !strings.Contains(out, "→ 200") {
		t.Errorf("debug log must contain HTTP request line, got: %q", out)
	}
}

// TestRetagDryRun: GET-манифест выполняется, PUT и POST (promotion) не
// выполняются, а печатаются DRY-RUN-строкой; итоговый образ вычисляется
// как в реальном запуске (спека 3, 6.1–6.2).
func TestRetagDryRun(t *testing.T) {
	var buf bytes.Buffer
	calls := &callLog{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("запрос %s %s не должен выполняться в dry-run", r.Method, r.URL.Path)
		}
		calls.add(r)
		_, _ = w.Write([]byte(validManifest))
	}))
	t.Cleanup(srv.Close)
	host := strings.TrimPrefix(srv.URL, "https://")

	c := New("harbor", WithDryRun(true), WithLogger(log.New(&buf, false)))
	c.http = srv.Client()
	c.auth = func(string) (string, bool, error) { return "", false, nil }

	img := Image{Host: host, Repo: "aggredator/admin", Tag: "old"}
	got, err := c.Retag(context.Background(), img, "new", "aggrelease")
	if err != nil {
		t.Fatalf("Retag в dry-run: %v", err)
	}
	want := Image{Host: host, Repo: "aggrelease/aggredator-admin", Tag: "new"}
	if got != want {
		t.Errorf("итоговый образ = %+v, want %+v", got, want)
	}
	if got := calls.snapshot(); !slices.Equal(got, []string{"GET /v2/aggredator/admin/manifests/old"}) {
		t.Errorf("к реестру дошёл только GET, вызовы: %v", got)
	}

	for _, want := range []string{
		"DRY-RUN: HTTP PUT https://" + host + "/v2/aggredator/admin/manifests/new",
		"DRY-RUN: HTTP POST https://" + host + "/api/v2.0/projects/aggrelease/repositories/aggredator-admin/artifacts?from=aggredator%2Fadmin%3Anew",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("лог dry-run не содержит %q:\n%s", want, buf.String())
		}
	}
}
