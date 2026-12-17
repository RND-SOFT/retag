# Spec Delta

## REMOVED Requirements

### Requirement: Поле fallback-branch манифеста
**Reason**: Поле `fallback-branch` удалено из манифеста — его поведение (единственная запасная ветка) заменено упорядоченным списком кандидатов `default-branch` (capability `release-branch-selection`). Манифесты с этим ключом разбираются успешно, ключ игнорируется.
**Migration**: Перенести `fallback-branch` последним элементом в `default-branch` (строкой через пробел или YAML-списком): `default-branch: "<прежняя default-branch> <прежний fallback-branch>"`.

### Requirement: Переход на fallback-ветку при ненайденной ветке сервиса
**Reason**: Заменено перебором кандидатов `default-branch` по приоритету (capability `release-branch-selection`).
**Migration**: Задать кандидатов в `default-branch` в порядке приоритета; первая существующая ветка используется автоматически.

### Requirement: Warning при срабатывании fallback
**Reason**: Заменено warning-строкой при пропуске кандидата (capability `release-branch-selection`).
**Migration**: Ничего — warning при переборе кандидатов выводится автоматически.

### Requirement: Fallback не применяется при не найденном проекте
**Reason**: Сохранено в новой формулировке «Проект не найден — немедленная ошибка» (capability `release-branch-selection`).
**Migration**: Ничего — поведение идентично.

### Requirement: Ошибка при ненайденной fallback-ветке
**Reason**: Заменено требованием «Исчерпание списка — ошибка последней ветки» (capability `release-branch-selection`).
**Migration**: Ничего — формат финальной ошибки сохранён.
