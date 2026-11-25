// Package registry — клиент реестра docker-образов: Docker Registry HTTP API V2
// и Harbor API v2.0 (спека 6.1–6.2).
//
// Ретеггирование выполняется без скачивания образа: манифест получается
// GET-запросом и перепубликуется PUT-ом под новым тегом без изменений (raw
// passthrough). Promotion — копирование артефакта в другой проект Harbor.
// Авторизация — HTTP Basic из docker-конфига (спека 7.2).
package registry

import (
	"fmt"
	"strings"
)

// Image — адрес образа: реестр, путь репозитория и тег.
type Image struct {
	Host string // реестр с опциональным портом: harbor.rnds.pro, host:5000
	Repo string // путь репозитория без ведущего слэша: aggredator/admin
	Tag  string // тег; "latest" если не указан
}

// Full — полное имя образа.
func (i Image) Full() string {
	return i.Host + "/" + i.Repo + ":" + i.Tag
}

// ParseImage разбирает полное имя образа по правилу docker reference (спека 4.2):
// первый сегмент пути — реестр, только если содержит '.', ':' или равен
// 'localhost'. Digest-ссылки (image@sha256:...) не поддерживаются, отсутствие
// тега трактуется как "latest". Первый сегмент без признаков реестра — ошибка:
// Ruby-версия молча трактовала его как реестр, здесь поведение исправлено
// сознательно.
func ParseImage(s string) (Image, error) {
	if strings.Contains(s, "@") {
		return Image{}, fmt.Errorf("digest-ссылки не поддерживаются: %s", s)
	}

	// Разделитель тега — последний ':', после которого нет '/'.
	name, tag := s, "latest"
	if idx := strings.LastIndex(s, ":"); idx >= 0 && !strings.Contains(s[idx+1:], "/") {
		name, tag = s[:idx], s[idx+1:]
	}
	if tag == "" {
		return Image{}, fmt.Errorf("пустой тег: %s", s)
	}

	// Хост — сегмент до первого '/': без '/' реестра в имени нет.
	slash := strings.Index(name, "/")
	if slash < 0 {
		return Image{}, fmt.Errorf("образ должен включать реестр: %s", s)
	}
	host := name[:slash]
	if !isRegistryHost(host) {
		return Image{}, fmt.Errorf("образ должен включать реестр: %s", s)
	}

	repo := name[slash+1:]
	if repo == "" {
		return Image{}, fmt.Errorf("пустой путь репозитория: %s", s)
	}

	return Image{Host: host, Repo: repo, Tag: tag}, nil
}

// isRegistryHost сообщает, является ли первый сегмент пути именем реестра
// (правило docker reference): содержит '.', ':' или равен 'localhost'.
func isRegistryHost(seg string) bool {
	return strings.Contains(seg, ".") || strings.Contains(seg, ":") || seg == "localhost"
}
