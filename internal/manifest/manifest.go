// Package manifest — чтение и разбор манифеста релиза release.yml (спека,
// docs/FUNCTIONAL.md, раздел 5). Файл сначала проходит рендер шаблона
// (text/template с функциями env и default), затем парсится как YAML.
//
// Порядок сервисов сохраняется по порядку следования в документе:
// yaml.v3 не гарантирует порядок при декодировании маппинга в map,
// поэтому корневой узел обходится напрямую через yaml.Node. Сервисы,
// чьи имена начинаются с ".", пропускаются — отключённый сервис
// (спека 5: способ «закомментировать» блок, т.к. в YAML нет блочных
// комментариев).
package manifest

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"gopkg.in/yaml.v3"
)

// Service — сервис релиза (спека 5): git-репозиторий и список образов.
type Service struct {
	Name   string   // имя — ключ секции services; в YAML не поле
	Repo   string   `yaml:"repo"`   // git-репозиторий: git@host:group/project.git
	Branch string   `yaml:"branch"` // опц.: переопределяет default-branch
	Suffix string   `yaml:"suffix"` // опц.: переопределяет default-suffix
	Images []string `yaml:"images"` // образы без тега; тег — ревизия репозитория
}

// BranchList — упорядоченный список веток-кандидатов (спека 5): поле
// default-branch задаётся скаляром (ветки через пробельные символы)
// или последовательностью YAML; порядок задаёт приоритет перебора.
type BranchList []string

// UnmarshalYAML разбирает обе формы поля default-branch. Скаляр —
// strings.Fields (пустые отбрасываются); последовательность — элементы
// по одному, пустые отбрасываются; null и пустое значение — пустой
// список. Скаляры снисходительны (число/bool трактуются как
// строка-кандидат — прежнее поведение одиночной формы; строгая проверка
// сломала бы некавыченные числоподобные ветки: 2.1, 2026). Ошибка —
// только маппинг и не-скалярный элемент списка.
func (b *BranchList) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		if value.Tag == "!!null" {
			*b = nil
			return nil
		}
		*b = BranchList(strings.Fields(value.Value))
		return nil
	case yaml.SequenceNode:
		list := make(BranchList, 0, len(value.Content))
		for _, item := range value.Content {
			var s string
			if err := item.Decode(&s); err != nil {
				return fmt.Errorf("default-branch: элемент списка не скаляр: %w", err)
			}
			if s = strings.TrimSpace(s); s != "" {
				list = append(list, s)
			}
		}
		*b = list
		return nil
	default:
		return fmt.Errorf("default-branch: ожидается строка или список веток")
	}
}

// Manifest — манифест релиза release.yml (спека 5).
type Manifest struct {
	Release         string     // имя релиза — итоговый тег образов и git-тегов
	DefaultBranches BranchList // опц.: ветки-кандидаты для всех сервисов; порядок — приоритет
	DefaultSuffix   string     // опц.: суффикс тега исходных образов по умолчанию
	Services        []Service
}

// Load читает манифест релиза (спека 5): файл → рендер шаблона → YAML →
// валидация. В шаблоне доступны функции:
//
//	env "NAME"               — значение переменной окружения;
//	default "val" (env ...)  — значение по умолчанию для пустой строки.
//
// Ошибки чтения, шаблона, YAML и валидации включают путь файла.
func Load(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("манифест %s: %w", path, err)
	}

	tmpl, err := template.New(filepath.Base(path)).Funcs(template.FuncMap{
		"env":     os.Getenv,
		"default": defaultString,
	}).Parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("манифест %s: %w", path, err)
	}

	var rendered bytes.Buffer
	if err := tmpl.Execute(&rendered, nil); err != nil {
		return nil, fmt.Errorf("манифест %s: %w", path, err)
	}

	var m Manifest
	if err := yaml.Unmarshal(rendered.Bytes(), &m); err != nil {
		return nil, fmt.Errorf("манифест %s: %w", path, err)
	}
	if err := m.validate(path); err != nil {
		return nil, err
	}
	return &m, nil
}

// defaultString — функция шаблона default: пустое val заменяется на def.
func defaultString(def, val string) string {
	if val == "" {
		return def
	}
	return val
}

// UnmarshalYAML разбирает корневой узел манифеста, сохраняя порядок
// сервисов (порядок следования в документе): пары «ключ-значение»
// обходятся напрямую, ключ services — маппинг «имя → настройки»,
// имя ключа становится полем Service.Name.
func (m *Manifest) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.MappingNode {
		return fmt.Errorf("манифест: ожидается маппинг верхнего уровня")
	}
	for i := 0; i+1 < len(value.Content); i += 2 {
		key, val := value.Content[i], value.Content[i+1]
		var err error
		switch key.Value {
		case "release":
			err = val.Decode(&m.Release)
		case "default-branch":
			err = val.Decode(&m.DefaultBranches)
		case "default-suffix":
			err = val.Decode(&m.DefaultSuffix)
		case "services":
			err = m.decodeServices(val)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// decodeServices разбирает секцию services (спека 5): порядок сервисов —
// по документу; имена, начинающиеся с ".", пропускаются (отключённый
// сервис), остальные декодируются с проставленным именем.
func (m *Manifest) decodeServices(value *yaml.Node) error {
	if value.Kind != yaml.MappingNode {
		return fmt.Errorf("манифест: services: ожидается маппинг «имя → настройки»")
	}
	for i := 0; i+1 < len(value.Content); i += 2 {
		name, cfg := value.Content[i], value.Content[i+1]
		if strings.HasPrefix(name.Value, ".") {
			continue
		}
		var svc Service
		if err := cfg.Decode(&svc); err != nil {
			return fmt.Errorf("манифест: services.%s: %w", name.Value, err)
		}
		svc.Name = name.Value
		m.Services = append(m.Services, svc)
	}
	return nil
}

// validate проверяет обязательные поля манифеста (спека 5): release и,
// для каждого сервиса, repo и images. Итоговая ветка (branch сервиса
// или default-branch) проверяется в release-пакете, здесь — только
// структура манифеста. Ошибки включают путь файла.
func (m *Manifest) validate(path string) error {
	if m.Release == "" {
		return fmt.Errorf("манифест %s: поле release обязательно", path)
	}
	for _, svc := range m.Services {
		if svc.Repo == "" {
			return fmt.Errorf("манифест %s: services.%s.repo обязательно", path, svc.Name)
		}
		if len(svc.Images) == 0 {
			return fmt.Errorf("манифест %s: services.%s.images обязательно", path, svc.Name)
		}
	}
	return nil
}

func (m *Manifest) ApplyBranchOverrides(overrides map[string]string) error {
	for name, ref := range overrides {
		found := false
		for i := range m.Services {
			if m.Services[i].Name == name {
				m.Services[i].Branch = ref
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("переопределение ветки: сервис %s не найден в манифесте", name)
		}
	}
	return nil
}

// ProjectName вычисляет имя GitLab-проекта из адреса репозитория (спека 6.3):
//
//	git@host:group/project.git     → "group/project" (часть после последнего ':');
//	https://host/group/project.git → "group/project" (url.Parse, path без крайних '/').
//
// Затем отбрасывается хвостовой суффикс ".git" — только хвостовой,
// глобальная замена не выполняется. Пустой результат — ошибка.
func ProjectName(repo string) (string, error) {
	path := ""
	if strings.Contains(repo, "://") {
		u, err := url.Parse(repo)
		if err != nil {
			return "", fmt.Errorf("не удалось определить проект GitLab из %q", repo)
		}
		path = strings.Trim(u.Path, "/")
	} else if idx := strings.LastIndex(repo, ":"); idx >= 0 {
		path = repo[idx+1:]
	}
	path = strings.TrimSuffix(path, ".git")
	if path == "" {
		return "", fmt.Errorf("не удалось определить проект GitLab из %q", repo)
	}
	return path, nil
}
