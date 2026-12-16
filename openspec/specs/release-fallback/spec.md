# release-fallback Specification

## Purpose

Запасная ветка релиза: манифест `release.yml` может объявлять `fallback-branch`, а сценарий `retag release` — продолжать выпуск сервиса с неё, когда его ветка не найдена в GitLab, вместо обрыва всего релиза.

## Requirements

### Requirement: Поле fallback-branch манифеста
Манифест релиза (`release.yml`) SHALL поддерживать опциональное поле верхнего уровня `fallback-branch` — имя запасной ветки для всех сервисов. Поле MUST быть необязательным: без него поведение релиза не меняется.

#### Scenario: Манифест с fallback-branch
- **WHEN** манифест содержит `fallback-branch: qa-latest` и разбирается командой `retag release`
- **THEN** значение `qa-latest` читается как запасная ветка релиза

#### Scenario: Манифест без fallback-branch
- **WHEN** манифест не содержит ключ `fallback-branch`
- **THEN** манифест разбирается успешно, запасная ветка не задана и поведение релиза совпадает с прежним

### Requirement: Переход на fallback-ветку при ненайденной ветке сервиса
Сценарий `retag release` SHALL для каждого сервиса использовать `fallback-branch`, если ревизия ветки сервиса не найдена в GitLab (ошибка `There is no '<branch>' revision at <project>` при существующем проекте). Запасная ветка SHALL применяться независимо от того, взята ли ветка сервиса из `services.<name>.branch` или из `default-branch`. С fallback-ветки выпускается тот же сервис: ревизия, ретеггирование образов, git-тег и строка Markdown-манифеста формируются по ревизии fallback-ветки.

#### Scenario: Ветка из default-branch не найдена
- **GIVEN** манифест задаёт `default-branch: master` и `fallback-branch: qa-latest`, сервис не задаёт собственную `branch`, и ветки `master` в проекте нет
- **WHEN** выполняется `retag release`
- **THEN** ревизия сервиса берётся из ветки `qa-latest` и релиз сервиса продолжается (образы ретеггируются, git-тег ставится на ревизию `qa-latest`)

#### Scenario: Явная ветка сервиса не найдена
- **GIVEN** манифест задаёт `fallback-branch: qa-latest`, сервис задаёт `branch: release`, и ветки `release` в проекте нет
- **WHEN** выполняется `retag release`
- **THEN** ревизия сервиса берётся из ветки `qa-latest` и релиз сервиса продолжается

### Requirement: Warning при срабатывании fallback
При переходе сервиса на `fallback-branch` сценарий SHALL выводить в лог warning-строку с именем проекта, ненайденной веткой и запасной веткой, чтобы было видно, что релиз собирается с другой ветки.

#### Scenario: Лог при переходе на fallback
- **GIVEN** ветка сервиса не найдена и задан `fallback-branch`
- **WHEN** релиз продолжается с fallback-ветки
- **THEN** в лог выводится warning, содержащий проект, ненайденную ветку и fallback-ветку

### Requirement: Fallback не применяется при не найденном проекте
Если GitLab-проект сервиса не найден, сценарий SHALL завершить релиз ошибкой `There is no '<branch>' revision at <project>` без попытки fallback: при отсутствии проекта запасная ветка тоже не существует.

#### Scenario: Проект GitLab не найден
- **GIVEN** манифест задаёт `fallback-branch: qa-latest`, и проект сервиса отсутствует в GitLab (404 на запрос ревизии)
- **WHEN** выполняется `retag release`
- **THEN** релиз завершается ошибкой `There is no '<branch>' revision at <project>`, попытки ревизии fallback-ветки не выполняется

### Requirement: Ошибка при ненайденной fallback-ветке
Fallback SHALL быть одноуровневым: если запасная ветка тоже не найдена в GitLab, сценарий SHALL завершить релиз ошибкой `There is no '<fallback-branch>' revision at <project>`; повторной подмены ветки не выполняется.

#### Scenario: Fallback-ветка тоже не найдена
- **GIVEN** ветка сервиса не найдена, задан `fallback-branch: qa-latest`, и ветки `qa-latest` в проекте нет
- **WHEN** выполняется `retag release`
- **THEN** релиз завершается ошибкой `There is no 'qa-latest' revision at <project>`
