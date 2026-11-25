package registry

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// readUserConfig читает ~/.docker/config.json; вынесен в переменную-функцию,
// чтобы тесты подменяли чтение файла без доступа к реальному HOME.
var readUserConfig = func() ([]byte, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(home, ".docker", "config.json"))
}

// dockerConfig — формат ~/.docker/config.json (спека 7.2).
type dockerConfig struct {
	Auths map[string]dockerAuthEntry `json:"auths"`
}

// dockerAuthEntry — запись auths[host] docker-конфига (спека 7.2).
type dockerAuthEntry struct {
	Auth string `json:"auth"`
}

// LoadAuth возвращает готовый Basic-креденшл (base64 "user:password") для хоста
// реестра из docker-конфига (спека 7.2): env DOCKER_AUTH_CONFIG (JSON формата
// ~/.docker/config.json), при отсутствии — файл ~/.docker/config.json.
// Файл/переменная отсутствуют или записи для хоста нет — ("", false, nil):
// анонимный доступ (осознанное поведение для CI, снятие падения Ruby на
// ENOENT). Невалидный JSON — ошибка.
//
// Значение auths[host].auth — уже base64(user:password), готовое значение
// заголовка "Authorization: Basic <auth>": не декодируется и не пересобирается.
func LoadAuth(host string) (basic string, ok bool, err error) {
	data, err := authConfigData()
	if err != nil {
		return "", false, err
	}
	if len(data) == 0 {
		return "", false, nil // конфига нет — анонимный доступ
	}

	var cfg dockerConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return "", false, fmt.Errorf("невалидный docker-конфиг: %w", err)
	}

	entry, found := cfg.Auths[host]
	if !found || entry.Auth == "" {
		return "", false, nil // записи для хоста нет — анонимный доступ
	}
	return entry.Auth, true, nil
}

// authConfigData возвращает содержимое docker-конфига: env DOCKER_AUTH_CONFIG
// (пустое значение трактуется как отсутствие), иначе — ~/.docker/config.json.
// Отсутствие файла — не ошибка: возвращается nil.
func authConfigData() ([]byte, error) {
	if env := os.Getenv("DOCKER_AUTH_CONFIG"); env != "" {
		return []byte(env), nil
	}

	data, err := readUserConfig()
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // файла нет — анонимный доступ
		}
		return nil, fmt.Errorf("чтение docker-конфига: %w", err)
	}
	return data, nil
}
