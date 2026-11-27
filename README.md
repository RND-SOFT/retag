# Retag

> CLI-утилита (Ruby) для управления тегами в Git (GitLab) и Docker (Registry V2 / Harbor) репозиториях.

**Retag** автоматизирует выпуск релизов: ретегирование и продвижение (promotion) docker-образов **без их скачивания**, создание тегов GitLab, а также сборные релизы набора сервисов по манифесту `release.yml`.

## Цели и задачи

- ретегировать docker-образы через Registry HTTP API (без `docker pull` / `docker push`);
- продвигать собранные образы между проектами Harbor;
- управлять тегами GitLab из CLI и CI-пайплайнов.

## Возможности

| Команда            | Назначение                                                                             |
| ------------------ | -------------------------------------------------------------------------------------- |
| `retag docker tag` | ретеггирование образа без скачивания; опционально — продвижение в другой проект Harbor |
| `retag repo tag`   | создание тега в GitLab-проекте (`--force` — перезапись существующего)                  |
| `retag release`    | выпуск релиза набора сервисов из манифеста `release.yml`                               |

Ключевые свойства:

- работа с образами через Docker Registry HTTP API V2 (GET/PUT манифеста — трафик в килобайтах, слои не перекачиваются);
- продвижение образов между проектами через Harbor API v2.0 (copy artifact);
- определение ревизии ветки через `git ls-remote` (в т.ч. разыменование аннотированных тегов `^{}`);
- идемпотентность: повторный запуск релиза безопасен, существующие теги на ту же ревизию не пересоздаются;
- манифест релиза — YAML с поддержкой ERB (в будущем изменится);
- вся конфигурация — через переменные окружения (`RETAG_*`, `GITLAB_*`, `DOCKER_AUTH_CONFIG`), удобно для CI;
- цветное структурированное логирование с отступами; `--verbose` — отладочный режим.

Подробное функциональное описание: [docs/FUNCTIONAL.md](docs/FUNCTIONAL.md).

## Установка

Ruby >= 2.5; в системе требуются `git` и `curl`.

```bash
gem install retag
```

или через Gemfile:

```ruby
gem 'retag'
```

Docker-образ утилиты собирается из `Dockerfile` репозитория (Ruby Alpine, проверяется на 3.2 и 3.4).

## Быстрый старт

```bash
# --- авторизация ---
export GITLAB_API_ENDPOINT=https://br.rnds.pro/api/v4
export GITLAB_API_PRIVATE_TOKEN=<token>
export DOCKER_AUTH_CONFIG='{"auths":{"harbor.rnds.pro":{"auth":"<base64 user:password>"}}}'

# --- ретеггировать образ без скачивания ---
retag docker tag --image=harbor.rnds.pro/aggredator/service:1f86c981-qa --tag=v1.2.3

# --- продвинуть образ в другой проект Harbor ---
retag docker tag --image=harbor.rnds.pro/aggredator/service:v1.2.3 --tag=v1.2.3 --project=aggrelease

# --- создать тег в GitLab-проекте ---
retag repo tag aggredator/service v1.2.3 --ref=master --message="Release v1.2.3"

# --- выпустить релиз набора сервисов из ./release.yml ---
retag release --name=v2026.11 --project=aggrelease
```

## Разработка

Go 1.27+; задачи сборки, тестов и линтеров — через [Task](https://taskfile.dev) (описаны в `Taskfile.yml`, полный список — `task --list`):

```bash
task build       # отладочная сборка для dlv → bin/retag
task test        # тесты
task coverage    # тесты с покрытием: coverage.html, junit.xml
task lint        # golangci-lint
task dist        # кросс-сборка платформ + чексуммы → dist/
```

Версия — из файла `VERSION` (go:embed); метаданные сборки (git-коммит, время, версия Go) — через ldflags.

Устаревшая Ruby-версия — в `ruby/` (`rake spec`, RSpec + WebMock + SimpleCov).

## Лицензия

MIT — см. [LICENSE](LICENSE).
