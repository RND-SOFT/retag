package registry

import (
	"os"
	"strings"
	"testing"
)

func TestLoadAuthEnv(t *testing.T) {
	// значение auth — уже base64(user:password), возвращается как есть.
	const secret = "dXNlcjpwYXNzd29yZA=="
	t.Setenv("DOCKER_AUTH_CONFIG", `{"auths":{"harbor.rnds.pro":{"auth":"`+secret+`"}}}`)

	basic, ok, err := LoadAuth("harbor.rnds.pro")
	if err != nil {
		t.Fatalf("LoadAuth: %v", err)
	}
	if !ok {
		t.Fatal("ok = false, want true")
	}
	if basic != secret {
		t.Errorf("basic = %q, want %q (значение без пересборки)", basic, secret)
	}
}

func TestLoadAuthEnvHostMissing(t *testing.T) {
	t.Setenv("DOCKER_AUTH_CONFIG", `{"auths":{"other.rnds.pro":{"auth":"abc"}}}`)

	basic, ok, err := LoadAuth("harbor.rnds.pro")
	if err != nil {
		t.Fatalf("LoadAuth: %v", err)
	}
	if ok || basic != "" {
		t.Errorf("LoadAuth = (%q, %v), want (\"\", false) — анонимный доступ", basic, ok)
	}
}

func TestLoadAuthEnvInvalidJSON(t *testing.T) {
	t.Setenv("DOCKER_AUTH_CONFIG", `{"auths":`)

	_, _, err := LoadAuth("harbor.rnds.pro")
	if err == nil {
		t.Fatal("want error for invalid JSON, got nil")
	}
	if !strings.Contains(err.Error(), "невалидный docker-конфиг") {
		t.Errorf("error = %q, want contains %q", err.Error(), "невалидный docker-конфиг")
	}
}

func TestLoadAuthFileMissing(t *testing.T) {
	// env пуст (трактуется как отсутствие), файла нет — анонимный доступ.
	t.Setenv("DOCKER_AUTH_CONFIG", "")
	withUserConfig(t, func() ([]byte, error) { return nil, os.ErrNotExist })

	basic, ok, err := LoadAuth("harbor.rnds.pro")
	if err != nil {
		t.Fatalf("LoadAuth: %v", err)
	}
	if ok || basic != "" {
		t.Errorf("LoadAuth = (%q, %v), want (\"\", false) — анонимный доступ", basic, ok)
	}
}

func TestLoadAuthFile(t *testing.T) {
	t.Setenv("DOCKER_AUTH_CONFIG", "")
	withUserConfig(t, func() ([]byte, error) {
		return []byte(`{"auths":{"host:5000":{"auth":"aG9zdDp1c2Vy"},"harbor.rnds.pro":{"auth":"dXNlcjpwYXNz"}}}`), nil
	})

	basic, ok, err := LoadAuth("harbor.rnds.pro")
	if err != nil {
		t.Fatalf("LoadAuth: %v", err)
	}
	if !ok || basic != "dXNlcjpwYXNz" {
		t.Errorf("LoadAuth = (%q, %v), want (\"dXNlcjpwYXNz\", true)", basic, ok)
	}

	// другого хоста в конфиге нет — анонимный доступ.
	basic, ok, err = LoadAuth("unknown.example")
	if err != nil {
		t.Fatalf("LoadAuth: %v", err)
	}
	if ok || basic != "" {
		t.Errorf("LoadAuth = (%q, %v), want (\"\", false) — анонимный доступ", basic, ok)
	}
}

func TestLoadAuthFileReadError(t *testing.T) {
	t.Setenv("DOCKER_AUTH_CONFIG", "")
	withUserConfig(t, func() ([]byte, error) { return nil, os.ErrPermission })

	_, _, err := LoadAuth("harbor.rnds.pro")
	if err == nil {
		t.Fatal("want error for unreadable config, got nil")
	}
}

// withUserConfig подменяет readUserConfig и восстанавливает после теста.
func withUserConfig(t *testing.T, fn func() ([]byte, error)) {
	t.Helper()
	orig := readUserConfig
	readUserConfig = fn
	t.Cleanup(func() { readUserConfig = orig })
}
