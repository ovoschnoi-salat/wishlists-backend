# Архитектура Wishlists

Backend Telegram Mini App для ведения списков желаний и координации подарков между друзьями. Основные сценарии и термины описаны в `mem:domain_model`. Путь запроса от Telegram до SQL и границы записи разобраны в `mem:data_flow`. Команды запуска, генерации и проверок собраны в `mem:development_guide`.

## Приложение

- Один Go-модуль `backend` и один HTTP-сервис. Версия Go в `go.mod` — 1.26.10, точка входа — `cmd/main.go`.
- При запуске `main` загружает конфигурацию из переменных окружения, создаёт пул PostgreSQL через `pgxpool`, применяет миграции Goose, связывает хранилище с сервисом и запускает HTTP-сервер. Конфигурация приложения находится в `internal/config`, HTTP-сервер и корректная остановка — в `pkg/http` и `pkg/graceful`.
- Прикладные маршруты Gin регистрируются в `internal/service/service.go` под `/api`. Middleware в `internal/middlewares/tgAuth.go` обрабатывает Telegram Mini App init data и передаёт данные пользователя через контекст запроса. Обработчики в `internal/service` работают с HTTP DTO, реализуют прикладные сценарии и вызывают `internal/store`. Часть условий доступа выражена в SQL.
- Swagger генерируется через Swaggo в `docs/`. UI Swagger подключается в окружении DEV. Для наблюдаемости используются zerolog и Prometheus.
- Правила организации файлов Go-сервиса, внедрения зависимостей, генерации моков и обработки ошибок описаны в `.agents/skills/go-service-logic/SKILL.md`.

## Данные и сборка

- PostgreSQL 18 в Docker Compose. Goose хранит версионируемую схему в `migrations/`. Те же миграции служат входом для sqlc вместе с `internal/store/sql/query.sql`.
- `sqlc.yaml` генерирует типизированный Go-код в `internal/store` для `pgx/v5`. В этом же пакете есть ручное дополнение `customQueries.sql.go`. При изменении схемы или типизированных запросов ориентиром служат миграции и SQL-исходник.
- Многостадийный `Dockerfile` собирает Linux-бинарник из `cmd/main.go` и помещает его вместе с миграциями в итоговый образ. Базовый `docker-compose.yml` объединяет backend, PostgreSQL, Nginx и стек наблюдаемости Grafana, Prometheus, Loki и Alloy. Файлы `docker-compose.dev.yml` и `docker-compose.prod.yml` задают различия окружений.
- `Makefile` связывает сборку и развёртывание через Compose, генерацию SQL и Swagger и работу с миграциями. Инструменты Goose, sqlc и Swaggo объявлены в блоке `tool` файла `go.mod`. Примеры с protobuf и gRPC в README расходятся с фактической точкой входа, которая запускает Gin HTTP API.
