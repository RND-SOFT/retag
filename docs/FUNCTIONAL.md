# Retag. Функциональная спецификация

Документ описывает функциональность и поведение утилиты `retag` подробнее, чем [README.md](../README.md).

Актуально для версии: **0.2.6**.

**Содержание**

1. [Назначение](#1-назначение)
2. [Глоссарий](#2-глоссарий)
3. [Архитектура и внешние зависимости](#3-архитектура-и-внешние-зависимости)
4. [CLI: общие сведения](#4-cli-общие-сведения)
5. [Команды](#5-команды)
6. [Манифест релиза `release.yml`](#6-манифест-релиза-releaseyml)
7. [Алгоритмы](#7-алгоритмы)
8. [Авторизация и доступы](#8-авторизация-и-доступы)
9. [Переменные окружения](#9-переменные-окружения)
10. [Логирование](#10-логирование)
11. [Обработка ошибок](#11-обработка-ошибок)
12. [Библиотечный API гема](#12-библиотечный-api-гема)
13. [Ограничения и известные особенности](#13-ограничения-и-известные-особенности)
14. [Тестирование и CI](#14-тестирование-и-ci)

---

## 1. Назначение

`retag` — CLI-утилита для автоматизации тегирования и релизного процесса в связке **GitLab + Docker Registry (Harbor)**.

Решаемые задачи:

1. **Ретеггирование docker-образов без скачивания** — присвоение образу нового тега через Docker Registry HTTP API V2 (перепубликация манифеста). Не требует `docker pull`/`docker push`, трафик — размер манифеста (килобайты), слои не перекачиваются.
2. **Продвижение (promotion) образов** между проектами Harbor — копирование артефакта в целевой проект через Harbor API v2.0.
3. **Управление тегами и релизами GitLab** — создание тегов (в т.ч. с перезаписью) и GitLab Release из CLI/CI.
4. **Сборные релизы** — «одна команда» для выпуска набора сервисов по манифесту `release.yml`: определение ревизий, ретеггирование всех образов, расстановка git-тегов, генерация Markdown-манифеста релиза.

Ключевое свойство — **идемпотентность**: повторный запуск операции (например, релиза) не пересоздаёт теги, уже указывающие на ту же ревизию.

## 2. Глоссарий

| Термин | Определение |
|---|---|
| Образ | Docker-образ, адресуемый `registry/project/repo:tag`, напр. `harbor.rnds.pro/aggredator/admin:1f86c981-qa` |
| Реестр (registry) | Сервис, реализующий Docker Registry HTTP API V2 (в инфраструктуре — Harbor) |
| Проект | Первый сегмент пути репозитория в реестре: `aggredator` в `harbor.rnds.pro/aggredator/admin` |
| Манифест | JSON-документ Registry V2 (schema v2), описывающий образ: `layers`, `config`, либо `manifests` (index/list) |
| Ретеггирование | Присвоение существующему образу нового тега без пересборки и перекачки слоёв |
| Promotion | Копирование артефакта в другой проект реестра (Harbor copy artifact) |
| Ревизия | Короткий SHA коммита (8 символов), на который указывает ветка или тег git-репозитория |
| Сервис | Единица релиза: git-репозиторий + список docker-образов (секция `services` манифеста) |
| Релиз | Именованная совокупность артефактов: теги образов, git-теги, Markdown-манифест |
| Манифест релиза | YAML-файл (по умолчанию `./release.yml`), описывающий состав релиза |

## 3. Архитектура и внешние зависимости

```
                 ┌────────────────────────────┐
                 │   CLI  bin/retag (Thor)    │
                 │  repo │ docker │ release   │
                 └─────────────┬──────────────┘
                               │
                 ┌─────────────▼──────────────┐
                 │ lib/retag                  │
                 │  Service → Image + Repo    │
                 │  Utils  (cmd!, dockerauth) │
                 │  Logger (отступы, теги)    │
                 └──────┬───────────┬─────────┘
                        │           │
        git CLI ────────┘           └──────── curl
        (ls-remote)                              │
        ┌───────────────────┐        ┌───────────▼────────────────┐
        │  GitLab REST API  │        │ Docker Registry HTTP API   │
        │  (теги, релизы)   │        │ V2 + Harbor API v2.0       │
        └───────────────────┘        └────────────────────────────┘
```

Компоненты:

- **CLI** (`bin/retag`) — Thor-приложение: субкоманды `repo`, `docker`, `release`; опции с env-переменными (префикс `RETAG`).
- **`Retag::Image`** — образ и операции с ним (манифест, ретеггирование, promotion).
- **`Retag::Repo`** — git-репозиторий: определение ревизии ветки, идемпотентное создание тега через GitLab API.
- **`Retag::Service`** — сервис релиза: связка репозитория и образов.
- **`Retag::Utils`** — выполнение внешних команд (`git`, `curl`) с логированием; чтение docker-авторизации.
- **`Retag::Logger`** — логгер с поддержкой отступов; в CLI оборачивается в `ActiveSupport::TaggedLogging`.

Внешние системы и инструменты:

| Зависимость | Протокол | Назначение |
|---|---|---|
| GitLab REST API (гем `gitlab`) | HTTPS | теги, релизы |
| Docker Registry HTTP API V2 | HTTPS | GET/PUT манифеста |
| Harbor API v2.0 | HTTPS | copy artifact (promotion) |
| `git` | CLI | `ls-remote` — определение ревизий |
| `curl` | CLI | все HTTP-запросы к реестру |

Требования к среде: Ruby >= 2.5 (CI-тестирование на 3.2 и 3.4), `git` и `curl` в `PATH`.

## 4. CLI: общие сведения

```
retag [--verbose] <команда> [аргументы] [опции]
```

- Глобальная опция `--verbose` — включает debug-уровень логирования (печать выполняемых команд).
- `retag version` (алиасы `-v`, `--version`) — выводит номер версии.
- При любом необработанном исключении процесс завершается **ненулевым кодом** (`exit_on_failure?`), что делает утилиту пригодной для CI.
- Иерархия команд:

```
retag
├── repo
│   ├── tag <project> <tag>      # создать тег в GitLab
│   └── release <project> <tag>  # создать GitLab Release
├── docker
│   └── tag                      # ретеггировать образ (+ promotion)
└── release                      # выпуск релиза по манифесту
```

## 5. Команды

### 5.1. `retag repo tag <project> <tag>`

Создаёт тег `<tag>` в GitLab-проекте `<project>` (путь вида `group/project` либо числовой ID).

| Опция | Тип | Env | По умолчанию | Описание |
|---|---|---|---|---|
| `--ref` | string | `RETAG_TAG_REF` | `master` | refspec, от которого ставится тег (ветка/тег/SHA) |
| `--message` | string | — | — | сообщение тега |
| `--force` | boolean | — | `false` | удалить существующий тег перед созданием |

Поведение:

1. Если задан `--force` — существующий тег удаляется (ошибка «тег не найден» игнорируется).
2. Тег создаётся через GitLab API (`create_tag`) от указанного `ref` с опциональным сообщением.
3. В лог выводится `>>> Repo <project>`, строки `From [<ref>]` / `To [<tag>]`, затем ответ API.

### 5.2. `retag repo release <project> <tag>`

Создаёт **GitLab Release** с именем и тегом `<tag>`.

| Опция | Тип | Env | По умолчанию | Описание |
|---|---|---|---|---|
| `--ref` | string | `RETAG_RELEASE_REF` | `master` | refspec, от которого создаётся релиз |
| `--description` | string | — | — | Markdown-описание релиза (пробелы по краям обрезаются) |

Релиз создаётся через `create_project_release` (name = tag_name = `<tag>`).

### 5.3. `retag docker tag`

Ретеггирование образа **без скачивания** (только манифест). Опционально — продвижение в другой проект Harbor.

| Опция | Env | По умолчанию | Описание |
|---|---|---|---|
| `--image` | `RETAG_TAG_IMAGE` | — (обязательна) | Полный образ. Тег опционален, тогда берётся `latest`. Пример: `harbor.rnds.pro/aggredator/service-uprid3:latest` |
| `--tag` | `RETAG_TAG_TAG` | — (обязательна) | Новый тег |
| `--project` | `RETAG_TAG_PROJECT` | — | Целевой проект Harbor (promotion) |
| `--api` | `RETAG_TAG_API` | `harbor` | Тип API реестра; реализован только `harbor` |
| `--suffix` | `RETAG_TAG_SUFFIX` | — | Суффикс, добавляемый к **исходному** тегу: `<image>:<tag>-<suffix>` |

Примеры:

```bash
# docker tag harbor.rnds.pro/aggredator/admin:1f86c981-qa harbor.rnds.pro/aggredator/admin:v1.2.3
retag docker tag --image=harbor.rnds.pro/aggredator/admin:1f86c981-qa --tag=v1.2.3

# суффикс добавляется к исходному тегу (пример из встроенной справки):
retag docker tag --image=registry/image:0a4bfc5 --tag=v1.2.3 --suffix stable
# эквивалентно: docker tag registry/image:0a4bfc5-stable registry/image:v1.2.3

# ретеггирование + продвижение в проект aggrelease:
retag docker tag --image=harbor.rnds.pro/aggredator/consul:1.20.1 \
                  --tag=1.20.1 --project=aggrelease
# результат: harbor.rnds.pro/aggrelease/aggredator-consul:1.20.1
```

Вывод в лог:

```
>>> Image harbor.rnds.pro/aggredator/admin
  From [1f86c981-qa]:  harbor.rnds.pro/aggredator/admin:1f86c981-qa
  To   [v1.2.3]:       harbor.rnds.pro/aggredator/admin:v1.2.3
```

Если тег не меняется (новый == исходному) — перепубликация манифеста пропускается; выполняется только проверка существования образа и (при наличии `--project`) promotion.

### 5.4. `retag release`

Выпуск релиза набора сервисов по манифесту (см. [раздел 6](#6-манифест-релиза-releaseyml)). Команда является субкомандой по умолчанию: `retag release` и `retag release release` эквивалентны.

| Опция | Env | По умолчанию | Описание |
|---|---|---|---|
| `--config` | `RETAG_RELEASE_CONFIG` | `./release.yml` | Путь к манифесту релиза (YAML + ERB) |
| `--name` | `RETAG_RELEASE_NAME` | значение `release` из манифеста | Имя релиза (переопределяет манифест) |
| `--project` | `RETAG_TAG_PROJECT` | — | Целевой проект Harbor для promotion всех образов |
| `--api` | `RETAG_RELEASE_API` | `harbor` | Тип API реестра |
| `--manifest` | — | `./manifest.md` | Файл для выгрузки Markdown-манифеста релиза |

Что делает команда — см. [7.5. Сценарий релиза](#75-сценарий-релиза-команда-retag-release).

## 6. Манифест релиза `release.yml`

YAML-файл, обрабатываемый **ERB** (можно использовать Ruby-вставки и `ENV`), затем YAML-парсером.

Формат:

```yaml
release: v2026.11              # имя релиза; может быть переопределено --name / RETAG_RELEASE_NAME
default-branch: master         # ветка по умолчанию для всех сервисов (опц.)
default-suffix: qa             # суффикс тега образов по умолчанию (опц.)

services:
  service-a:                   # имя сервиса (идентификатор)
    repo: git@br.rnds.pro:aggredator/service-a.git   # git-репозиторий (SSH-форма!)
    branch: release            # (опц.) переопределить default-branch
    suffix: prod               # (опц.) переопределить default-suffix
    images:                    # образы сервиса; тег = ревизия репозитория (+ суффикс)
      - harbor.rnds.pro/aggredator/service-a

  .disabled-service:           # имя, начинающееся с '.', — сервис отключён (игнорируется)
    repo: git@br.rnds.pro:aggredator/legacy.git
    images:
      - harbor.rnds.pro/aggredator/legacy
```

Правила:

| Поле | Обязательность | Описание |
|---|---|---|
| `release` | да | имя релиза — итоговый тег образов и git-тегов |
| `default-branch` | опц. | ветка по умолчанию (при отсутствии — ветка не задаётся) |
| `default-suffix` | опц. | суффикс тега исходных образов по умолчанию |
| `services.<name>.repo` | да | git-репозиторий в форме `git@host:group/project.git` |
| `services.<name>.branch` | опц. | ветка сервиса (override `default-branch`) |
| `services.<name>.suffix` | опц. | суффикс образов сервиса (override `default-suffix`) |
| `services.<name>.images` | да | список имён образов **без тега**; тегом служит ревизия репозитория |
| имя сервиса начинается с `.` | — | сервис исключается из релиза (способ «закомментировать» блок, т.к. в YAML нет блочных комментариев) |

Пример использования ERB:

```yaml
release: <%= ENV.fetch('CI_COMMIT_REF_NAME', 'manual') %>
```

## 7. Алгоритмы

### 7.1. Ретеггирование образа (`Retag::Image#retag!`)

Вход: образ `registry/project/repo:tag`, новый тег `newtag`, опционально целевой проект.

1. **Получение манифеста**: `GET https://<host>/v2/<repo>/manifests/<tag>` с заголовком `Accept: application/vnd.docker.distribution.manifest.v2+json` (docker schema v2). Ответ валидируется: JSON обязан содержать `layers`, `config` или `manifests` — иначе ошибка (обычно это HTML-страница ошибки или сообщение реестра).
2. Манифест записывается во временный файл.
3. **Перепубликация** (только если `newtag != tag`): `PUT https://<host>/v2/<repo>/manifests/<newtag>` с телом — манифестом и `Content-Type: application/vnd.docker.distribution.manifest.v2+json`. Пустой ответ curl = успех; непустый — текст ошибки, исключение.
4. **Promotion** — если задан `newproject` и он отличается от текущего проекта (первого сегмента пути): см. [7.2](#72-продвижение-promotion).
5. Возвращается новый объект `Image` с итоговым адресом и тегом.

Слои образа не передаются — операция затрагивает только манифест.

### 7.2. Продвижение (promotion)

Реализовано только для `api == harbor` (иначе — исключение `Unable to promote ... Unimplemented`).

Алгоритм (Harbor copy artifact API):

1. Целевой проект — `newproject` (напр. `aggrelease`).
2. Имя целевого репозитория — исходный путь, в котором `/` заменены на `-`:
   `aggredator/service-uprid3` → `aggredator-service-uprid3` (Harbor репозиторий не может содержать `/`, иерархию кодируют дефисами).
3. Запрос: `POST https://<host>/api/v2.0/projects/<newproject>/repositories/<repo-flat>/artifacts?from=<repo>:<newtag>`.
4. Пустой ответ — успех; непустой — исключение.

Итоговый адрес: `<host>/<newproject>/<repo-flat>:<newtag>`,
напр. `harbor.rnds.pro/aggredator/consul:1.20.1` → `harbor.rnds.pro/aggrelease/aggredator-consul:1.20.1`.

Если целевой проект совпадает с текущим — шаг promotion пропускается.

### 7.3. Определение ревизии репозитория (`Retag::Repo#revision`)

Ревизия — короткий SHA (8 первых символов) коммита, на который указывает ветка.

1. `git ls-remote <repo> <branch>^{}` — суффикс `^{}` [разыменовывает](https://mirrors.edge.kernel.org/pub/software/scm/git/docs/gitrevisions.html#_specifying_revisions) аннотированный тег до коммита (нужно, если в `branch` указан тег).
2. Если пусто — `git ls-remote <repo> <branch>` (обычная ветка / легковесный тег / SHA).
3. Из вывода берётся строка, оканчивающаяся на `/<branch>`; SHA обрезается до 8 символов.
4. Ничего не найдено — исключение `There is no '<branch>' revision at <repo>`.

Имя проекта GitLab (`Retag::Repo#name`) вычисляется из адреса репозитория: последний сегмент после `:` без `.git`: `git@br.rnds.pro:aggredator/admin.git` → `aggredator/admin`.

### 7.4. Создание git-тега (`Retag::Repo#tag!`) — идемпотентность

1. Запрашивается существующий тег через GitLab API.
2. Если тег существует и его `commit.short_id` равен ревизии — операция завершается успехом **без пересоздания** (повторный запуск релиза безопасен).
3. Если тега нет — создаётся через `create_tag` на текущей ревизии с сообщением.
4. Если тег существует, но указывает на **другую** ревизию — ошибку вернёт GitLab API (перезапись без `--force` не выполняется).

### 7.5. Сценарий релиза (команда `retag release`)

1. Манифест читается, рендерится ERB, парсится YAML; имя релиза — `--name` или поле `release`.
2. Формируется список сервисов (имена, начинающиеся с `.`, пропускаются).
3. Сообщение git-тегов: `Release <имя> at <ISO8601-время запуска>`.
4. Для каждого сервиса:
   1. Определяется ревизия ветки репозитория (алгоритм [7.3](#73-определение-ревизии-репозитория-retagreporevision)).
   2. Каждый образ сервиса получает тег `<ревизия>` + суффикс (если задан): `harbor.rnds.pro/aggredator/admin` + `1f86c981` + `-qa`.
   3. Каждый образ ретеггируется в `<имя релиза>` (алгоритм [7.1](#71-ретеггирование-образа-retagimageretag)); при заданном `--project` выполняется promotion ([7.2](#72-продвижение-promotion)).
   4. В git-репозитории ставится тег `<имя релиза>` на ревизию (алгоритм [7.4](#74-создание-git-тега-retagrepotag--идемпотентность)).
   5. Для каждого образа в Markdown-манифест добавляется строка с именем сервиса, версией (исходным тегом) и итоговым адресом образа.
5. Markdown-манифест записывается в файл `--manifest` (по умолчанию `./manifest.md`).

Типовой вывод:

```
*** Starting 'Release v2026.11 at 2026-11-25T12:00:00+03:00'...
service-a, 1f86c981@master:
  ==> Releasing service service-a from git@…:aggredator/service-a.git at master:
    >>> Image harbor.rnds.pro/aggredator/service-a
      From [1f86c981-qa]:  harbor.rnds.pro/aggredator/service-a:1f86c981-qa
      To   [v2026.11]:     harbor.rnds.pro/aggrelease/aggredator-service-a:v2026.11
    >>> Repo git@…:aggredator/service-a.git
      From [1f86c981]:  …~1f86c981@master
      To   [v2026.11]:  …~1f86c981@v2026.11
*** Completed 'Release v2026.11 at …'
```

### 7.6. Формат выходного Markdown-манифеста (`manifest.md`)

```markdown
## Services

* **Name**: `service-a`<br>**Version**: 1f86c981-qa<br>**Image**: harbor.rnds.pro/aggrelease/aggredator-service-a:v2026.11
* **Name**: `admin`<br>**Version**: 1f86c981-qa<br>**Image**: harbor.rnds.pro/aggrelease/aggredator-admin:v2026.11
```

- **Version** — исходный тег образа (ревизия + суффикс) — фактическая версия выпущенного артефакта;
- **Image** — итоговое полное имя образа (после ретеггирования и, при наличии, promotion).

## 8. Авторизация и доступы

### 8.1. GitLab (теги и релизы)

Гем `gitlab` (клиент `Gitlab.client`), конфигурация через переменные окружения:

| Переменная | Назначение |
|---|---|
| `GITLAB_API_ENDPOINT` | базовый URL API, напр. `https://br.rnds.pro/api/v4` |
| `GITLAB_API_PRIVATE_TOKEN` | приватный токен пользователя/CI |

### 8.2. Docker Registry / Harbor (манифесты, promotion)

Docker-конфиг берётся из env `DOCKER_AUTH_CONFIG` (JSON, формат `~/.docker/config.json`), при отсутствии — из `~/.docker/config.json`. Для хоста реестра используется поле:

```json
{
  "auths": {
    "harbor.rnds.pro": { "auth": "<base64(user:password)>" }
  }
}
```

Значение `auth` (base64 от `user:password`) декодируется и передаётся в `curl -u <user:password>`. Если записи для хоста нет — запрос выполняется без авторизации (рассчитано на анонимный доступ реестра).

### 8.3. Git (определение ревизий)

`git ls-remote` выполняется от текущего пользователя — требуется доступ к репозиториям по SSH-ключу (адреса репозиториев в манифесте — в SSH-форме `git@host:group/project.git`).

## 9. Переменные окружения

Префикс утилиты — `RETAG`. Фактическое поведение (см. также [13](#13-ограничения-и-известные-особенности)):

| Переменная | Команда | По умолчанию | Назначение |
|---|---|---|---|
| `GITLAB_API_ENDPOINT` | repo, release | — | URL GitLab API |
| `GITLAB_API_PRIVATE_TOKEN` | repo, release | — | токен GitLab |
| `DOCKER_AUTH_CONFIG` | docker, release | `~/.docker/config.json` | docker-конфиг с `auths` |
| `RETAG_TAG_REF` | repo tag | `master` | refspec источника тега |
| `RETAG_RELEASE_REF` | repo release | `master` | refspec источника релиза |
| `RETAG_TAG_IMAGE` | docker tag | — (обязательна) | образ для ретеггирования |
| `RETAG_TAG_TAG` | docker tag | — (обязательна) | новый тег |
| `RETAG_TAG_PROJECT` | docker tag, **release** | — | целевой проект Harbor |
| `RETAG_TAG_API` | docker tag | `harbor` | тип API реестра |
| `RETAG_TAG_SUFFIX` | docker tag | — | суффикс исходного тега |
| `RETAG_RELEASE_CONFIG` | release | `./release.yml` | путь к манифесту |
| `RETAG_RELEASE_API` | release | `harbor` | тип API реестра |
| `RETAG_RELEASE_NAME` | release | `release` из манифеста | имя релиза |
| `BUILDVERSION` | (сборка гема) | — | суффикс версии при `gem build` (используется в CI) |

`--manifest` (выходной Markdown-файл) переменной окружения не имеет.

## 10. Логирование

- Логгер — `ActiveSupport::TaggedLogging` поверх `Retag::Logger` (STDOUT), уровень `info`; `--verbose` поднимает до `debug`.
- **Отступы**: вложенные блоки (образ → операции, сервис → образы) сдвигаются на 2 пробела (`Retag::Logger#shift`/`with_shift`) — вывод отражает иерархию операций.
- **Теги внешних команд**: каждая команда нумеруется (`CMD001`, `CMD002`…) и выводится в debug; её stdout — `OUT001` (info), stderr — `ERR001` (error). При `capture: true` stdout в лог не дублируется (используется программно).
- **Цвет** (`colorize`): жёлтый — теги/имена, зелёный/циан — статусы релиза, `light_black` — отладочная информация.

## 11. Обработка ошибок

| Ситуация | Поведение |
|---|---|
| Ненулевой код возврата внешней команды (`git`, `curl`) | исключение `Execution failed <code>: <cmd>` |
| PUT/POST в реестр вернул непустое тело | исключение с текстом ответа (тело ответа — сообщение реестра об ошибке) |
| Манифест не похож на образ (нет `layers`/`config`/`manifests`) | исключение с содержимым ответа |
| Ветка/тег репозитория не найдены (`git ls-remote` пуст) | `There is no '<branch>' revision at <repo>` |
| Promotion при `api != harbor` | `Unable to promote image <repo> -> <newrepo> ... Unimplemented` |
| Существующий git-тег указывает на другую ревизию | ошибку возвращает GitLab API при создании тега |
| Любое исключение в CLI | ненулевой код выхода процесса (пригодно для CI) |

## 12. Библиотечный API гема

Гем можно использовать как библиотеку:

```ruby
require 'retag'

Retag::VERSION          # => '0.2.6'
Retag::Error            # базовый класс ошибок

# --- образ ---
image = Retag::Image.new('harbor.rnds.pro/aggredator/admin', '1f86c981-qa', api: 'harbor')
image.full              # => 'harbor.rnds.pro/aggredator/admin:1f86c981-qa'
image.repo              # => 'aggredator/admin'
image.get_manifest      # => { 'schemaVersion' => 2, 'config' => {...}, 'layers' => [...] }
new = image.retag!('v1.2.3', newproject: 'aggrelease')
new.full                # => 'harbor.rnds.pro/aggrelease/aggredator-admin:v1.2.3'

# --- git-репозиторий ---
repo = Retag::Repo.new('git@br.rnds.pro:aggredator/admin.git', 'master')
repo.name               # => 'aggredator/admin'
repo.revision           # => '1f86c981' (короткий SHA ветки)
repo.tag!('v1.2.3', message: 'Release v1.2.3')  # идемпотентно

# --- сервис релиза ---
cfg = { 'repo' => 'git@br.rnds.pro:aggredator/admin.git',
        'images' => ['harbor.rnds.pro/aggredator/admin'] }
service = Retag::Service.new('admin', cfg, 'v1.2.3', branch: 'master', suffix: 'qa', api: 'harbor')
service.images          # образы с тегом <ревизия><-суффикс>
service.revision        # делегируется репозиторию
```

Вспомогательные механизмы (`Retag::Utils`):

- `cmd!(command, capture:)` — запуск внешней команды с логированием и контролем кода возврата;
- глобальный флаг `$dryrun` — режим «только логировать, не выполнять» (используется в тестах; из CLI не включается);
- `dockerauth(hostname)` — данные авторизации docker для хоста.

## 13. Ограничения и известные особенности

1. **Promotion только для Harbor**: при `--api` ≠ `harbor` продвижение в другой проект невозможно — исключение.
2. **Content-Type манифеста** — фиксированный `application/vnd.docker.distribution.manifest.v2+json` (docker schema v2); работа с OCI-манифестами не заявлена (валидация ответа допускает также index/list — поле `manifests`).
3. **Внешние инструменты**: обязательны `git` и `curl` в `PATH`.
4. **`retag docker tag --image`**: имя реестра с явным портом (напр. `host:5000/img:tag`) не поддерживается — опция разбивается по `:`.
5. **Формат репозитория в манифесте**: ожидается SSH-форма `git@host:group/project.git` — из неё вычисляется имя GitLab-проекта. HTTPS-URL дадут неверное имя.
6. **Расхождение справки и кода** (справка команды `retag release`): для `--project` фактически читается `RETAG_TAG_PROJECT` (в справке — `RETAG_RELEASE_PROJECT`); для `--api` — `RETAG_RELEASE_API` (в справке — `RETAG_TAG_API`).
7. **Тег исходного образа при релизе** — всегда короткий SHA (8 симв.) ревизии + суффикс.
8. **Dry-run** (`$dryrun`) доступен только программно.
9. Сообщение git-тега релиза содержит локальное время машины в ISO8601.

## 14. Тестирование и CI

Тесты:

- **RSpec** + **WebMock** (внешние HTTP блокируются/мокаются) + **SimpleCov** (покрытие: HTML-отчёт для GitLab + консольный);
- `spec/retag/image_spec.rb` — таблицы сценариев:
  - ретеггирование набора реальных образов (проверка итоговых полных имён);
  - promotion в проект `aggrelease` (проверка «выравнивания» пути дефисами);
- `spec/retag_spec.rb` — проверка версии.

Локально:

```bash
bin/setup    # зависимости
rake spec    # тесты
rake         # тесты + RuboCop
```

GitLab CI (`.gitlab-ci.yml`):

| Стейдж | Job | Что делает |
|---|---|---|
| tests | `ruby-3.2`, `ruby-3.4` | rspec в docker-контейнерах (docker-compose), артефакты JUnit (`rspec*.xml`), отчёт покрытия |
| build | `build` (только master) | `gem build` c суффиксом версии `BUILDVERSION` = `CI_PIPELINE_ID`, артефакт — `.gem` |
| deploy | `pushgem` (только master) | публикация гема на rubygems.org |
| deploy | `rebuild:aggimages` (вручную) | триггер пересборки базовых образов (aggredator/core/base) |
