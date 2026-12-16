# Design

## Context

Сейчас при `retag release` ревизия ветки сервиса запрашивается один раз (`runner.service` → `GitLabAPI.Revision`); любая ошибка обрывает релиз. GitLab API отвечает HTTP 404 и на отсутствующий проект, и на отсутствующий ref — клиент (`internal/gitlab`) превращает любой 404 в ошибку `There is no '<ref>' revision at <project>` без различения причин. Логгер (`internal/log`) имеет уровни `Infof`/`Debugf`/`Errorf` — warning-уровня нет.

Мотивация и требования — в proposal.md и спецификации `specs/release-fallback/spec.md`.

## Goals / Non-Goals

**Goals:**

- Поле `fallback-branch` в манифесте и переход на неё при ненайденной ветке сервиса (любой: явной или `default-branch`).
- Различение «ref не найден» (fallback применяется) и «проект не найден» (fallback не применяется) с сохранением текста ошибки `There is no '<ref>' revision at <project>`.
- Warning-строка в логе при срабатывании fallback.

**Non-Goals:**

- Fallback на уровне отдельного сервиса (`services.<name>.fallback-branch`) — только уровень манифеста.
- Цепочка fallback-веток (fallback для fallback).
- Применение fallback вне сценария `retag release` (команда `repo` не затрагивается).

## Decisions

### 1. Типизированная ошибка «ревизия не найдена» в пакете gitlab

`noRevision` (пакет `internal/gitlab`) возвращается в трёх случаях: 404 с телом «404 Project Not Found», 404 с телом «404 Ref Not Found», пустой список коммитов. Вместо `fmt.Errorf` вводится тип:

```go
type RevisionNotFoundError struct {
    Ref           string
    Project       string
    ProjectMissing bool
}
```

`Error()` сохраняет точный текст `There is no '<ref>' revision at <project>` (спека 10, тесты на текст не меняются). Поле `ProjectMissing=true` ставится, когда тело 404-ответа содержит `Project Not Found`; 404 «Ref Not Found» и пустой список коммитов дают `ProjectMissing=false`.

Альтернативы: сопоставление по строке ошибки в release-пакете — хрупко, отвергнуто; изменение сигнатуры `Revision` (возврат флага) — ломает интерфейс `GitLabAPI` и его фейков, отвергнуто.

### 2. Fallback-логика в `runner.service` (пакет release)

Единое место разрешения ветки и ревизии уже здесь. После первого `Revision` при ошибке: `errors.As` → `*gitlab.RevisionNotFoundError`, при `r.m.FallbackBranch != ""` и `!rnf.ProjectMissing` — warning в лог и повторный `Revision` с fallback-веткой; переменная `branch` перезаписывается fallback-веткой, поэтому все последующие шаги (From-строки, git-тег, Markdown) работают с ней без отдельных ветвлений. Повторная ошибка (в т.ч. fallback на отсутствующем ref) — обычный возврат ошибки. Проверка до вызова `Revision` не нужна: отсутствие `fallback-branch` отключает поведение целиком.

### 3. Метод `Warnf` в логгере

В `internal/log` добавляется `Warnf` — строка с префиксом `WARNING: ` по аналогии с `Errorf` (`"ERROR: "`), без цвета (палитра логов не определяет warning-цвет; жёлтый занят тегами/именами). Формат строки: `WARNING: There is no '<branch>' revision at <project>, falling back to '<fallback>'`.

Альтернатива — печатать через `Errorf`: неверная семантика (fallback не ошибка, релиз продолжается).

### 4. Поле `FallbackBranch` в манифесте

В `Manifest` добавляется `FallbackBranch string`, разбор ключа `fallback-branch` в `UnmarshalYAML` по образцу `default-branch`. Кросс-валидация с `default-branch` не нужна: fallback осмыслен и без него (явные `branch` сервисов).

### 5. Уточнение docs/FUNCTIONAL.md

Формулировки, внесённые в спеку заранее, уточняются по принятым решениям: fallback действует для любой ненайденной ветки сервиса (не только `default-branch`), только при существующем проекте; в типовой вывод (6.5) добавляется WARNING-строка. Правятся только ячейки строки `fallback-branch` таблицы раздела 5 и абзац 6.3 — переформатирование таблиц не выполняется.

## Risks / Trade-offs

- [Различение причин 404 по телу ответа привязано к формулировкам GitLab («Project Not Found» / «Ref Not Found»)] → при смене формулировок 404-проекта будет трактоваться как «ref не найден»: выполнится бессмысленная попытка fallback и релиз упадёт с ошибкой по fallback-ветке — деградация graceful, данные не искажаются.
- [Релиз собирается с fallback-ветки незаметно для последующих этапов CI] → warning-строка фиксирует каждый переход; текст содержит ненайденную и запасную ветку.
- [Warning печатается до Shift(2) блока сервиса] → строка видна на верхнем уровне лога, не теряется внутри блока образа.

## Migration Plan

Обратимо-совместимое изменение: без `fallback-branch` в манифесте поведение идентично текущему. Откат — удаление поля из манифеста или реверт кода.

## Open Questions

Нет.
