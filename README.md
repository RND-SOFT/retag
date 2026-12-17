# Retag

<p align="center">
  <a href="README.en.md">English</a> |
  <a href="README.md">Русский</a> 
</p>

> CLI-утилита (Go) для управления тегами в Git (GitLab) и Docker (Registry V2 / Harbor) репозиториях.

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
- определение ревизии ветки через GitLab API (эквивалент `git ls-remote <ref>^{}`);
- `default-branch` — упорядоченные ветки-кандидаты (строка через пробел или YAML-список): релиз идёт по первой существующей ветке, приоритет — позицией;
- `--branch` / `RETAG_RELEASE_BRANCH` — переопределение ветки отдельного сервиса без правки манифеста (`<сервис>=<ref>`, семантика явной ветки, остальные сервисы — по манифесту);
- идемпотентность: повторный запуск релиза безопасен, существующие теги на ту же ревизию не пересоздаются;
- манифест релиза — YAML с Go-шаблонами (`env`, `default`);
- вся конфигурация — через переменные окружения (`RETAG_*`, `GITLAB_*`, `DOCKER_AUTH_CONFIG`), удобно для CI;
- цветное структурированное логирование с отступами; `--verbose` — отладочный режим;
- `--dryrun` — пробный запуск: изменяющие запросы (`PUT`/`POST`/`DELETE`) печатаются, но не выполняются (`GET` выполняются — план по реальным данным);
- чистый Go без cgo и вызова внешних утилит (git, curl) — один статический бинарник.

Подробное функциональное описание: [docs/FUNCTIONAL.md](docs/FUNCTIONAL.md).

## Установка

Через `go install` (нужен Go 1.27+):

```bash
go install github.com/RnD-Soft/retag/cmd/retag@latest
```

Готовый бинарник — из GitHub-релиза
([RnD-Soft/retag/releases](https://github.com/RnD-Soft/retag/releases)):

```bash
curl -fsSL https://github.com/RnD-Soft/retag/releases/latest/download/retag-linux-amd64 -o retag
chmod +x retag
sudo mv retag /usr/local/bin/
```

## Быстрый старт

```bash
# --- авторизация ---
# если GITLAB_API_ENDPOINT не задан, используется CI_API_V4_URL (GitLab CI)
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

# --- переопределить ветку отдельного сервиса, не меняя release.yml ---
retag release --name=v2026.11 --branch=filatorgo=9573fff4
# несколько сервисов (env-форма, пары через запятую):
RETAG_RELEASE_BRANCH="filatorgo=9573fff4,auth=12fe35ae" retag release --name=v2026.11

# --- посмотреть план релиза, ничего не меняя ---
retag release --name=v2026.11 --project=aggrelease --dryrun
```

## Зеркала

[![Github](https://lysander.rnds.pro/api/v1/badgen/github/@RND-SOFT/green?icon=git&label=Github)](https://github.com/RND-SOFT/retag)
[![Gitflic](https://lysander.rnds.pro/api/v1/badgen/github/@RNDSOFT/blue?icon=git&label=Gitflic)](https://gitflic.ru/project/rndsoft/retag)
[![Gitverse](https://lysander.rnds.pro/api/v1/badgen/github/@RNDSOFT/purple?icon=git&label=Gitverse)](https://gitverse.ru/rndsoft/retag)
