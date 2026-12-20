# Руководство по разработке

`mem:architecture` описывает компоненты. `mem:data_flow` содержит маршруты исполнения и границы записи. Команды ниже выполняются из корня репозитория.

## Локальный запуск

1. Используй Go 1.26.10, указанный в `go.mod`, и Docker Compose. Возьми имена переменных и пример значений из `.env.example`. Если локального `.env` ещё нет, скопируй шаблон в `.env`.
2. Для запуска Go-сервиса на хосте подними только базу: `docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d db`. Dev-слой публикует порт PostgreSQL 5432, имя базы — `wishlists`. Дождись готовности БД к соединениям.
3. Передай Go-процессу переменные окружения явно. Пример для локальных значений PostgreSQL из шаблона:

   ```sh
   PG_DSN='postgres://postgres:postgres@localhost:5432/wishlists?sslmode=disable&timezone=UTC' \
   LISTEN_ADDR='127.0.0.1:8000' STAGE=dev go run ./cmd
   ```

   При своих настройках БД используй собственный DSN. Приложение читает окружение процесса и применяет Goose-миграции из `migrations/` до начала обслуживания запросов. `TLS_CERT_FILE` и `TLS_KEY_FILE` задают TLS прямого HTTP-сервера при наличии обоих значений. Для локального HTTP оставь их незаданными. В `dev` Swagger UI доступен по `http://127.0.0.1:8000/api/swagger/index.html`. Прикладные запросы ожидают Telegram Mini App init data в `Authorization`. Для проверки в режиме `prod` нужны корректные данные и `BOT_TOKEN`.
4. Полный dev-стек запускается через `make deploy-dev`. В этом режиме проверь параметры TLS Nginx: шаблон использует значения `TLS_CERT_FILE` и `TLS_KEY_FILE` как пути внутри контейнера, а dev-тома монтируют файлы как `/cert.pem` и `/key.pem`. При необходимости добавь локальный Compose override, чтобы смонтированные пути соответствовали значениям в шаблоне. `make stop-dev` останавливает dev-стек.

Проверка итоговой конфигурации без подключения к Docker daemon:

```sh
docker compose --env-file .env.example -f docker-compose.yml -f docker-compose.dev.yml config --quiet
```

## Изменения API и SQL

- Новый или изменённый маршрут сверяй с `RegisterHandlers`, HTTP DTO и Swaggo-аннотациями. Клиентский формат ошибок определяют `internal/subcodeErrors/response.go` и `codes/errorCode.go`. После изменения API выполняй `go tool swag init --generalInfo cmd/main.go` или `make generate-swagger`.
- Изменения схемы добавляй в `migrations/` как Goose SQL с секциями Up и Down. Цель `make create-migration NAME=имя_миграции` создаёт заготовку. `make migrate-up` и `make migrate-down` работают с локальной БД, DSN для них формирует Makefile из `.env`.
- Типизированные запросы меняй в `internal/store/sql/query.sql`, затем выполняй `go tool sqlc generate` или `make generate-sql`. `go tool sqlc compile` проверяет согласованность схемы и запросов. `internal/store/customQueries.sql.go` поддерживается вручную. Рукописный `internal/store/customQueries.sql.go` предоставляет запуск `store.Queries` в транзакции. Go-генераторы объявлены в `go.mod`; прямой вызов `go tool` обходит установку бинарников через `make install-utils`.

## Тесты, статические проверки и стиль

- Проверки прав доступа проходят через Gin и PostgreSQL. Запусти `go test -tags=integration ./internal/service` с `TEST_POSTGRES_DSN` для доступной тестовой PostgreSQL 18. Нужны права создать и удалить отдельную схему. Набор применяет миграции по версию 3, добавляет образцы старых данных и применяет текущую схему. Отдельный сценарий проверяет применение и откат миграции 00004 с сохранением обычных разрешений.
- Локальные правила новых unit-тестов описаны в `.agents/skills/testing/SKILL.md` и его references. Тест рядом с исходником, тег `unit`, табличные сценарии с `name`, `setup` и применимыми `want` и `wantErr`, `t.Parallel()` в тесте и подтестах. Изолируй данные и моки каждого подтеста. Сохраняй формат существующей таблицы при расширении теста. Проверяй наблюдаемый результат и ошибки зависимости. Не копируй внешние импорты из примера: `testify` и `gomock` не объявлены в `go.mod` этого проекта.
- Отдельного линтера, целей Make для quality checks и CI-конфигурации в checkout не найдено. Базовые команды: `gofmt -w` для изменённых Go-файлов, `go vet ./...`, `go test -tags=unit ./...`. Для проверки форматирования без записи: `gofmt -l cmd internal pkg docs`.
- Следуй существующему разделению: HTTP-разбор, прикладные проверки и DTO в `internal/service`, SQL в `internal/store`, ошибки через `subcodeErrors.SendResponse`. Генерируемые файлы обновляй инструментом из его входных файлов.
