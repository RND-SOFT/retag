# Proposal

## Why

В release-cloud существует «specific»-режим релиза: один сервис берётся не по указателю потока (default-branch), а по явно переданному ref (sha/тег/ветка). Сейчас это требует правки манифеста `release.yml` — отдельного коммита и риска задеть другие сервисы. Нужен способ переопределить ветку отдельного сервиса на лету, не меняя манифест: пайплайн передаёт ref параметром, остальные сервисы продолжают браться по указателю потока.

## What Changes

- Команда `retag release` получает повторяемый флаг `--branch <сервис>=<ref>`: `retag release --branch filatorgo=9573fff4`.
- Env-форма `RETAG_RELEASE_BRANCH` — одна строка, пары `<сервис>=<ref>`, разделитель — запятая: `RETAG_RELEASE_BRANCH="filatorgo=9573fff4,auth=12fe35ae"`.
- Precedence — стандартный для репо (флаг > env > default): при заданном хотя бы одном `--branch` env полностью игнорируется.
- Парсинг пар: пробельные символы вокруг сервиса и ref отбрасываются; ошибка при отсутствии `=`, пустом сервисе, пустом ref, дубликате сервиса внутри одного источника (текст ошибки называет сервис). Имена сервисов в манифестах — `[a-z0-9-]`, конфликтов с `=`/`,` нет.
- Применение — в сценарии релиза сразу после загрузки манифеста, до цикла по сервисам (fail-fast): переопределение заменяет `services.<name>.branch` целиком, семантика — как у явной ветки (одиночный кандидат без перебора default-branch).
- Валидация fail-fast: неизвестное имя сервиса (включая точечные `.disabled` — они исключены при разборе манифеста и переопределены быть не могут) — ошибка до любых обращений к GitLab/registry: ничего не протегировано наполовину.
- Спека: дельта в живую capability `release-branch-selection` — ADDED requirement «Переопределение ветки сервиса через CLI/env», MODIFIED requirement «Явная ветка сервиса перекрывает список целиком» (уточнение: при отсутствии переопределения из CLI/env).
- Документация: `docs/FUNCTIONAL.md` (4.3, 5, 6.3, 6.5, 8), `README.md` / `README.en.md`. Версия: patch `1.1.3` → `1.1.4`.

## Capabilities

### New Capabilities

### Modified Capabilities

- `release-branch-selection`: переопределение ветки отдельного сервиса через CLI/env — формат пар, приоритет источников, границы (неизвестный сервис, `.disabled`, пустой ref), fail-fast валидация до побочных эффектов; уточнение требования про явную ветку сервиса.

## Impact

- `internal/cli/release.go` — флаг `--branch` (StringArray) с env-дефолтом `RETAG_RELEASE_BRANCH`, парсинг пар, precedence «флаг вытесняет env».
- `internal/release/release.go` — поле `Options.Branches`; применение после `manifest.Load` до лога и цикла.
- `internal/manifest/manifest.go` — метод применения переопределений с валидацией имён сервисов.
- Тесты: `internal/cli/release_test.go`, `internal/release/release_test.go`, `internal/manifest/manifest_test.go`.
- Документация: `docs/FUNCTIONAL.md`, `README.md`, `README.en.md`, `internal/version/VERSION` → `1.1.4`.
