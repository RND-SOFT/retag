# Tasks

## 1. Пакет gitlab: типизированная ошибка «ревизия не найдена»

- [x] 1.1 Заменить `noRevision` на `RevisionNotFoundError{Ref, Project, ProjectMissing}` с `Error()` в прежнем тексте `There is no '<ref>' revision at <project>`; в `Revision` при 404 парсить тело (`Project Not Found` → `ProjectMissing=true`), пустой список коммитов и «Ref Not Found» → `ProjectMissing=false`; `go build ./...` проходит, текст ошибки не изменился
- [x] 1.2 Дополнить `internal/gitlab/gitlab_test.go`: 404 с телом «404 Project Not Found» → `errors.As` даёт `ProjectMissing=true`; 404 «404 Ref Not Found» и пустой список коммитов → `ProjectMissing=false`; текст ошибки в обоих случаях `There is no '...' revision at ...`; `go test ./internal/gitlab/` зелёный

## 2. Пакет log: warning-уровень

- [x] 2.1 Добавить `Warnf` — строка с префиксом `WARNING: ` после отступа (по образцу `Errorf`, без цвета); тест в `internal/log` на префикс и отступ; `go test ./internal/log/` зелёный

## 3. Манифест: поле fallback-branch

- [x] 3.1 В `internal/manifest/manifest.go` добавить поле `FallbackBranch` и разбор ключа `fallback-branch` в `UnmarshalYAML` (по образцу `default-branch`); тесты в `manifest_test.go`: манифест с `fallback-branch` читает значение, без ключа — пустое значение и успешный разбор; `go test ./internal/manifest/` зелёный

## 4. Сценарий release: fallback-переход

- [x] 4.1 В `runner.service`: после первой ошибки `Revision` при `FallbackBranch != ""`, `errors.As` → `*gitlab.RevisionNotFoundError` и `!ProjectMissing` — `Warnf` («WARNING: There is no '<branch>' revision at <project>, falling back to '<fallback>'») и повторный `Revision` с fallback-веткой с перезаписью `branch`; повторная ошибка возвращается как раньше; `go build ./...` проходит
- [x] 4.2 Дополнить `internal/release/release_test.go`: ветка `default-branch` не найдена → релиз идёт с fallback-ветки (ревизия fallback-ветки в ретеге и git-теге); явная `branch` сервиса не найдена → тоже fallback; fallback не задан → прежняя ошибка; 404-проект (`ProjectMissing=true`) → ошибка без второй попытки ревизии (фейк считает вызовы `Revision`); fallback-ветка не найдена → ошибка `There is no '<fallback>' revision at ...` и ровно два вызова `Revision`; в выводе лога присутствует WARNING-строка; `go test ./internal/release/` зелёный

## 5. Документация

- [x] 5.1 Уточнить `docs/FUNCTIONAL.md` без переформатирования таблиц: строка `fallback-branch` в таблице раздела 5 — «запасная ветка, если ветка сервиса (branch или default-branch) не найдена в GitLab»; абзац 6.3 — fallback только при существующем проекте и только для ненайденного рефа, warning-строка при переходе; пример конфига дополнить комментарием в стиле соседних строк; `grep fallback-branch docs/FUNCTIONAL.md` показывает согласованные формулировки

## 6. Итоговая проверка

- [x] 6.1 `go test ./...` и `go vet ./...` зелёные; `task build` (или эквивалент из Taskfile) собирает бинарник
- [x] 6.2 Ручной прогон `retag release --dryrun` на манифесте с `fallback-branch` и несуществующей веткой: WARNING-строка в логе, релиз продолжается с fallback-ветки, Markdown-манифест содержит ревизию fallback-ветки
