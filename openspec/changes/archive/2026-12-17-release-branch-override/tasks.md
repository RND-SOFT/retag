# Tasks

## 1. Спека и парсинг в CLI

- [x] 1.1 Change `release-branch-override` создан: `.openspec.yaml`, `proposal.md`, `design.md`, дельта `specs/release-branch-selection/spec.md` (ADDED + MODIFIED), `tasks.md`; `openspec validate release-branch-override` валиден
- [x] 1.2 В `internal/cli/release.go`: флаг `--branch` (StringArray, env-дефолт `RETAG_RELEASE_BRANCH`, env разбивается по запятым на элементы-пары; пустое env — пустой срез); `parseBranchPairs` — чистая функция: `strings.Cut` по `=`, trim сервиса и ref, ошибки (нет `=`, пустой сервис, пустой ref, дубликат сервиса в срезе — текст называет сервис) на русском; вызов в `buildReleaseOptions`; `go build ./...` проходит
- [x] 1.3 Тесты `internal/cli/release_test.go`: парсинг флага (одна пара, несколько `--branch`, trim), env-форма (одна пара, несколько через запятую, с пробелами), precedence «флаг вытесняет env целиком» (в т.ч. без ошибки дубликата), ошибки формата (нет `=`, пустой сервис, пустой ref, дубликат — называет сервис) до создания клиентов; `go test ./internal/cli/` зелёный

## 2. Применение в release и манифесте

- [x] 2.1 `internal/manifest/manifest.go`: метод `ApplyBranchOverrides(map[string]string) error` — находит сервис по имени, присваивает `Branch = ref` целиком; не найден (включая `.disabled`, исключённые при разборе) — ошибка с именем сервиса; `go build ./...` проходит
- [x] 2.2 `internal/release/release.go`: `Options.Branches map[string]string`; `Run` вызывает `ApplyBranchOverrides` сразу после `manifest.Load`, до имени релиза, сообщения тега и лога; `go vet ./...` зелёный
- [x] 2.3 Тесты `internal/release/release_test.go`: override-сервис резолвится по override-ref ровно одним вызовом Revision (assert по журналу), остальные сервисы — по кандидатам default-branch; override перекрывает явную `branch:` манифеста; неизвестный сервис — ошибка и ноль вызовов Revision/Retag/CreateTag; `.disabled`-сервис как цель — ошибка и ноль вызовов; `go test ./internal/release/` зелёный
- [x] 2.4 Тесты `internal/manifest/manifest_test.go`: применение одной и нескольких пар, чужие сервисы не тронуты, неизвестный сервис — ошибка, `.disabled`-сервис из загруженного манифеста — ошибка; `go test ./internal/manifest/` зелёный

## 3. Документация и версия

- [x] 3.1 `docs/FUNCTIONAL.md`: §4.3 — добавить строку `--branch`/`RETAG_RELEASE_BRANCH` в таблицу опций (существующие строки не переформатировать), §5 — упоминание переопределения после таблицы правил, §6.3 — уточнение про переопределение как источник явной ветки, §6.5 — шаг применения до цикла (fail-fast, приоритет над явной веткой, precedence флаг > env), §8 — строка в таблицу env
- [x] 3.2 `README.md` и `README.en.md`: пример в quick start + пункт в ключевых свойствах; формулировки ru/en параллельны
- [x] 3.3 `internal/version/VERSION` → `1.1.4`; `task build` собирает, `./bin/retag release --help` показывает `--branch`

## 4. Итоговая проверка

- [x] 4.1 `go test -count=1 ./...`, `go vet ./...`, `task lint` — зелёные; `openspec validate release-branch-override` валиден
- [x] 4.2 Независимое ревью @img: замечания разобраны (исправлено/отклонено с аргументом)
