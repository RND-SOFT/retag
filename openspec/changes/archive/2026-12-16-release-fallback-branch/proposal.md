# Proposal

## Why

При выпуске релиза (`retag release`) отсутствие ветки хотя бы у одного сервиса (ошибка `There is no '<branch>' revision at <project>`) обрывает весь сценарий. В реальных релизах часть репозиториев отстаёт: ветка `default-branch` ещё не создана, и релиз невозможно собрать, пока все сервисы не приведут ветки к единому виду. Нужен способ указать запасную ветку, чтобы релиз собирался и без неё.

Спека (`docs/FUNCTIONAL.md`, раздел 5 и 6.3) уже дополнена полем `fallback-branch` — изменение реализует описанное поведение в коде.

## What Changes

- В манифест `release.yml` добавляется опциональное поле `fallback-branch` — запасная ветка уровня манифеста.
- При выпуске релиза: если ветка сервиса (явная `services.<name>.branch` или `default-branch`) не найдена в GitLab (ошибка `There is no '<branch>' revision at <project>` при существующем проекте), релиз продолжается с `fallback-branch` вместо падения.
- Не найден сам проект GitLab — fallback не применяется: проект не найден ⇒ запасная ветка тоже не существует, возвращается ошибка как раньше.
- Срабатывание fallback логируется warning-строкой, чтобы было видно, что сервис собирается с другой ветки.
- Fallback одноуровневый: если и `fallback-branch` не найдена — релиз падает с исходной ошибкой про fallback-ветку.
- `fallback-branch` задаётся только на уровне манифеста; override на уровне сервиса (`services.<name>.fallback-branch`) не вводится.
- `docs/FUNCTIONAL.md` уточняется по итогам решений: fallback действует для любой не найденной ветки (не только `default-branch`) и только при существующем проекте; warning-строка добавляется в типовой вывод.

## Capabilities

### New Capabilities

- `release-fallback`: запасная ветка релиза — поле `fallback-branch` манифеста `release.yml` и поведение сценария `retag release` при ненайденной ветке сервиса (переход на fallback-ветку, условия и границы fallback, логирование).

### Modified Capabilities

## Impact

- `internal/manifest/manifest.go` — новое поле `FallbackBranch` в `Manifest`, разбор ключа `fallback-branch` в `UnmarshalYAML`.
- `internal/release/release.go` — определение ветки сервиса и повторный запрос ревизии через `GitLabAPI.Revision` при ошибке «ревизия не найдена»; warning в лог.
- `internal/gitlab/gitlab.go` — возможно, выделение различимой ошибки «ref не найден» (сейчас `noRevision` возвращает просто `fmt.Errorf`), чтобы release-пакет мог отличить её от «проект не найден» и прочих ошибок API.
- Тесты: `internal/manifest/manifest_test.go`, `internal/release/release_test.go`.
- Документация: `docs/FUNCTIONAL.md` (уточнение формулировок разделов 5 и 6.3).
