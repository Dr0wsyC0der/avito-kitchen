# Avito Kitchen

API для заказа еды без регистрации и пример интеграции кафе «Лист». Покупатель выбирает товары одного заведения, проверяет сумму, оформляет и отслеживает заказ. Сотрудник управляет предложением и отвечает за приготовление и доставку.

[Условия Авито](https://github.com/brawler2011/avito-backend-trainee-assignment-autumn-2026/blob/main/backend-trainee-assignment-autumn-2026.md) · [План](docs/plan.md) · [Проверка требований](docs/verification.md) · [Решения](docs/decisions/README.md) · [Измерения](docs/load-testing.md) · [Технический промпт](docs/prompt.md)

## Запуск

В каталоге проекта с Docker Compose v2 выполните

```sh
docker compose up --build
```

Compose запустит два PostgreSQL, применит миграции, загрузит демоданные и дождётся готовности зависимостей. Для фонового запуска используйте `make up`. Остановка через `make down` сохраняет именованные тома. Повторный запуск сохраняет изменения меню и заказов.

| Сервис | Интерфейс | Доступ |
|---|---|---|
| Kitchen | [Scalar](http://localhost:8080/docs) · [OpenAPI](http://localhost:8080/openapi.yaml) | Каталог открыт, для партнёров нужен X-API-Key |
| Кафе | [Scalar](http://localhost:8081/docs) · [OpenAPI](http://localhost:8081/openapi.yaml) | X-Staff-Key со значением `demo-staff` |
| Worker | Внутренний порт 8080 | Проверки состояния и метрики |

Для загрузки интерфейса Scalar нужен доступ к jsDelivr. YAML доступен локально. Сервисы слушают опубликованные порты только на loopback. У каждого есть `/health/live`, `/health/ready` с проверкой БД и `/metrics`.

### Данные для проверки

| Заведение | UUID оканчивается на | Ключ | Сценарий |
|---|---|---|---|
| Лист | 001 | demo-leaf | Открыто, webhook подключён |
| Лавка | 002 | demo-shop | Яблоко, заказы видны через Partner API |
| Закат | 003 | demo-sunset | Закрыто |

В «Листе» есть чай за 150 ₽ без лимита, пять булочек по 90 ₽, кофе в стоп-листе и пирог с нулевым остатком. UUID заведений и товаров приведены в [seed.sql](deployments/seed.sql). Для второго и третьего партнёров доступен опрос списка заказов. По умолчанию сотрудник действует вручную.

## Как пройти сценарий

1. Откройте обе страницы Scalar. В Kitchen найдите кафе через `GET /api/v1/restaurants?open=true&kind=cafe` или товар через `GET /api/v1/search?q=Чай`. Меню возвращает строки с категорией, ценой, стоп-листом и доступным количеством. Параметры страницы — limit от 1 до 100 и offset, по умолчанию 20 и 0.
2. Соберите корзину на клиенте. Проверьте сумму через preview. Для оформления передайте тот же состав, адрес и новый случайный Idempotency-Key. При PRICE_CHANGED перечитайте меню и запросите согласие с новой ценой. При INSUFFICIENT_STOCK уменьшите количество. После успешного ответа сохраните order_id и token.
3. Откройте очередь в Scalar кафе с X-Staff-Key. Выберите полученный заказ, примите через accept. Через PATCH статуса последовательно передайте COOKING, READY, IN_DELIVERY, DELIVERED. Обновляйте заказ как гость по X-Order-Token. В истории появятся шесть записей.
4. Для проверки отказа создайте новый заказ с новым ключом. Отклоните его через reject с причиной либо отмените как гость до подтверждения. Без решения за пять минут заказ перейдёт в TIMED_OUT.
5. Через API кафе измените цену или stopped, установите stock_quantity, проверьте результат в меню. PUT меню атомарно добавляет и обновляет переданные позиции по external_id в границах владельца. Отсутствующие позиции остаются, для временного снятия с продажи используйте stopped. PATCH availability меняет доступность заведения для новых заказов.

### Пример в Bash

Для генерации ключа и разбора ответа нужны Python 3 и jq. В Scalar достаточно заполнить параметры формы.

```bash
api=http://localhost:8080/api/v1
cafe=http://localhost:8081
venue=10000000-0000-4000-8000-000000000001
curl -s "$api/restaurants/$venue/menu"
cart='{"restaurant_id":"10000000-0000-4000-8000-000000000001","items":[{"item_id":"30000000-0000-4000-8000-000000000001","price":15000,"quantity":1}]}'
curl -s "$api/orders/preview" -H 'Content-Type: application/json' -d "$cart"
key=$(python3 -c 'import uuid; print(uuid.uuid4())')
body=$(echo "$cart" | jq '.address="Москва, Примерная 1"')
receipt=$(curl -fsS "$api/orders" -H 'Content-Type: application/json' -H "Idempotency-Key: $key" -d "$body")
id=$(echo "$receipt" | jq -r .order_id)
token=$(echo "$receipt" | jq -r .token)
curl -s "$api/orders/$id" -H "X-Order-Token: $token"
curl -s "$api/partner/orders?status=CREATED" -H 'X-API-Key: demo-leaf'
staff='X-Staff-Key: demo-staff'
curl -s "$cafe/orders" -H "$staff"
curl -s -X POST "$cafe/orders/$id/accept" -H "$staff"
for step in COOKING READY IN_DELIVERY DELIVERED; do
  curl -fsS -X PATCH "$cafe/orders/$id/status" -H "$staff" -H 'Content-Type: application/json' -d "{\"status\":\"$step\"}"
done
curl -s "$api/orders/$id" -H "X-Order-Token: $token"
```

Повторите POST с тем же ключом и телом, чтобы получить исходный чек. Другое тело вернёт 409. Ветка отмены для отдельного заказа — `curl -X POST "$api/orders/$id/cancel" -H "X-Order-Token: $token"`. Ответы об ошибках содержат code, message и request_id.

## Архитектура

Go 1.27.3, net/http, slog, pgx/v5 с pgxpool, PostgreSQL 17, sqlc 1.30.0, golang-migrate 4.20.1. Контракты [платформы](api/openapi.yaml) и [ресторана](api/restaurant.yaml) описаны в OpenAPI 3.0.3. oapi-codegen 2.9.0 генерирует маршруты, типы и HTTP-клиент. Версии библиотек зафиксированы в go.mod и go.sum.

### C4 · уровень 2, контейнеры

```mermaid
flowchart TB
 guest["Гость · веб-клиент"] -->|HTTP| api["Kitchen API · Go"]
 api -->|pgx| db[("Kitchen · PostgreSQL")]
 worker["Worker · Go"] -->|аренда и SLA| db
 worker -->|HMAC webhook| cafe["Лист · Go"]
 cafe -->|Partner API| api
 cafe --> leaf[("Leaf · PostgreSQL")]
 human["Сотрудник"] -->|HTTP| cafe
 sim["Симулятор · профиль testing / load"] -.->|HTTP| cafe
 prom["Prometheus"] -.-> api & worker & cafe
 graf["Grafana"] --> prom
```

Три процесса собираются из одного репозитория. API и worker используют общую схему. Кафе имеет собственные учётные данные, БД и миграции. Сетевая граница позволяет воспроизвести реальный сбой доставки. Симулятор подключается только при тестировании.

### C4 · уровень 3, компоненты платформы

```mermaid
flowchart LR
 http["net/http"] --> guard["app · логи, лимит, recovery"]
 guard --> validation["Проверка OpenAPI"]
 validation --> router["contract · маршруты"]
 router --> catalog["transport · каталог"]
 router --> handlers["transport · заказы и партнёры"]
 handlers --> store["kitchen.Store · транзакции"]
 store --> logic["order · корзина и переходы"]
 store --> db["db · sqlc + pgx"]
 catalog --> db
 db --> pg[("PostgreSQL")]
 worker["outbox.Worker"] --> store
 worker --> db
 worker --> sign["webhook · подпись"]
```

Правила расчёта и переходов находятся в `internal/order`. Адаптеры `internal/kitchen` объединяют операции в транзакции. Для списка заказов используются три выборки на страницу — заказы, строки и история. Секреты и тела запросов в журнал не записываются.

## Данные

```mermaid
erDiagram
 restaurants ||--o{ restaurant_api_keys : authenticates
 restaurants ||--o{ menu_categories : groups
 restaurants ||--o{ menu_items : offers
 menu_categories ||--o{ menu_items : includes
 restaurants ||--o{ orders : serves
 orders ||--|{ order_items : contains
 menu_items ||--o{ order_items : snapshots
 orders ||--|{ order_status_history : changes
 orders ||--o| idempotency_keys : replays
 orders ||--o{ outbox_events : publishes
 restaurants {
  uuid id PK
  text name
  boolean is_open
  text webhook_url
 }
 menu_items {
  uuid id PK
  uuid restaurant_id FK
  uuid category_id FK
  text external_id
  bigint price
  int stock_quantity
  int reserved_quantity
  boolean stopped
 }
 orders {
  uuid id PK
  uuid restaurant_id FK
  bytea guest_digest
  text status
  int version
  bigint total
  timestamptz deadline
 }
 outbox_events {
  uuid id PK
  uuid order_id FK
  int version
  uuid lease
  text state
  timestamptz next_attempt_at
 }
 inbox {
  uuid event_id PK
  timestamptz received_at
 }
 tickets {
  uuid id PK
  int version
  jsonb snapshot
 }
```

[Миграции платформы](migrations/kitchen) отделены от [миграций ресторана](migrations/restaurant). Две последние таблицы, inbox и tickets, живут в БД ресторана. Связь между БД — UUID из сообщения. У гостя нет профиля, доступ проверяется по хешу токена. Ключ партнёра хранится как SHA-256. Внешний идентификатор позиции уникален внутри заведения. Время хранится в TIMESTAMPTZ, сеансы БД настроены на UTC. Цены в копейках, название, внешний код и цена копируются в заказ.

## CJM

Оценка отражает ожидаемое удобство шага, это гипотеза для проектирования. Покупатель при новой цене решает, согласен ли он с суммой. После таймаута видит TIMED_OUT и может выбрать другое кафе. Сотрудник при нехватке ингредиента останавливает продажу позиции и отклоняет заказ с причиной. Повторный webhook после сетевого сбоя оставляет одну карточку.

```mermaid
journey
 title Путь покупателя
 section Выбор
  Ищу кафе или чай: 4: Гость
  Закрыто — меняю кафе: 2: Гость
  Проверяю наличие: 4: Гость
 section Корзина
  Наполняю корзину: 5: Гость
  Цена выросла — сверяю: 2: Гость
  Сохраняю токен: 4: Гость
 section Ожидание
  Ждать или отменить?: 3: Гость
  Таймаут — ищу снова: 2: Гость
  Отслеживаю доставку: 5: Гость
```

```mermaid
journey
 title Смена в кафе
 section Подготовка
  Открываю меню: 4: Сотрудник
  Учитываю резерв: 2: Сотрудник
 section Новый заказ
  После сбоя нет дубля: 4: Сотрудник
  Проверяю срок: 3: Сотрудник
  Нет блюда — отказ: 2: Сотрудник
 section Исполнение
  Принимаю заказ: 4: Сотрудник
  Передаю курьеру: 4: Сотрудник
  Завершаю заказ: 5: Сотрудник
```

## Состояния, резерв и конкуренция

```mermaid
stateDiagram-v2
 [*] --> CREATED
 CREATED --> ACCEPTED
 CREATED --> CANCELLED
 CREATED --> REJECTED
 CREATED --> TIMED_OUT
 ACCEPTED --> COOKING
 COOKING --> READY
 READY --> IN_DELIVERY
 IN_DELIVERY --> DELIVERED
 CANCELLED --> [*]
 REJECTED --> [*]
 TIMED_OUT --> [*]
 DELIVERED --> [*]
```

У каждого перехода есть инициатор, время и версия. В CREATED отменяет гость, отклоняет или подтверждает партнёр. На границе срока и позже разрешён только таймаут. Решение проверяется после FOR UPDATE заказа по clock_timestamp(). Конечные состояния неизменяемы.

Для ограниченных товаров доступно `stock_quantity − reserved_quantity`. NULL у запаса означает безлимит, ноль — отсутствие товара. Стоп-лист независим. Preview читает цены и проверяет наличие без резерва. При создании одинаковые позиции суммируются до 1000 единиц, цены дублей должны совпадать. Максимум 100 входных строк. Чужие товары и переполнение суммы отклоняются.

```mermaid
sequenceDiagram
 participant G as Гость
 participant A as API
 participant P as PostgreSQL
 G->>A: POST orders + ключ
 A->>P: BEGIN и блокировка ключа
 alt Тот же запрос
 P-->>A: Чек и зашифрованный токен
 A->>P: COMMIT
 else Новая операция
 A->>P: Заведение FOR SHARE, позиции FOR UPDATE
 A->>A: Сверка цен и количества
 alt Ошибка
 A->>P: ROLLBACK
 else Корзина доступна
 A->>P: Заказ, строки, резерв, история, outbox, ключ
 A->>P: COMMIT
 end
 end
 A-->>G: Чек либо ошибка
```

READ COMMITTED дополняется FOR SHARE заведения и FOR UPDATE строк в порядке UUID. При подтверждении уменьшаются и физический запас, и резерв. В остальных исходах CREATED уменьшается только резерв. CHECK не разрешает установить остаток ниже резерва. Для безлимитной позиции тип фиксируется на момент продажи. Переход на ограниченный запас действует на новые заказы. Отмена после принятия вне MVP.

### Повторы клиента

Для каждой покупки генерируйте случайный UUID v4. Ключ содержит 32–100 символов и должен оставаться конфиденциальным. Advisory lock сериализует запросы с одним ключом. Хеш нормализованного состава с адресом защищает от подмены запроса. Для чтения и отмены нужен независимый случайный токен. Для повторной выдачи он запечатан AES-GCM с ключом, производным от REPLAY_SECRET и ключа повтора. Исходный чек доступен минимум 24 часа, далее worker удаляет истёкшие записи партиями. После очистки повтор может создать новый заказ. При компрометации ключа и тела можно воспроизвести запрос.

### Webhook, сбой и восстановление

```mermaid
sequenceDiagram
 participant W as Worker
 participant P as Kitchen DB
 participant R as Ресторан
 participant D as Leaf DB
 W->>P: SKIP LOCKED и запись lease
 P-->>W: Партия после commit
 W->>P: Чтение снимка и проверка версии
 W->>R: POST webhook с подписью
 R->>D: BEGIN, inbox и версия, COMMIT
 alt Ответ получен
 R-->>W: 204
 W->>P: sent при действующей аренде
 else Обрыв
 W->>P: Назначить повтор или dead
 end
```

История и outbox для заведений с webhook записываются совместно. Worker забирает до 16 записей через SKIP LOCKED и отправляет до восьми запросов одновременно. После полной партии обработка продолжается сразу, после неполной следующий опрос через 250 мс. Аренда действует 30 секунд. Ответ принимается только от текущего владельца. HTTP timeout составляет 3 секунды. После ошибки действует экспоненциальная задержка со случайной добавкой. На восьмой неудаче событие переходит в dead, требуется ручной разбор. Отправленные записи удаляются через семь дней.

Семантика at-least-once допускает повторы. Каждое сообщение содержит полный снимок, event_id и версию заказа. Перед запросом worker пропускает вытесненные версии. Ресторан проверяет HMAC-SHA256 исходных байтов, в одной транзакции записывает inbox и принимает только более свежую версию. Статус sent также включает пропущенные устаревшие снимки. При потере ответа повтор безопасен. Если сеть задержала старый снимок до прихода отмены, последнее слово остаётся за проверкой статуса на платформе.

```mermaid
sequenceDiagram
 participant C as Гость или worker
 participant A as Store.Move
 participant P as PostgreSQL
 participant R as Ресторан
 C->>A: CANCELLED либо TIMED_OUT
 A->>P: FOR UPDATE заказа, затем время БД
 alt Разрешено
 A->>P: Снять резерв, увеличить версию, история и событие
 A->>P: COMMIT
 R->>A: Позднее принятие
 A-->>R: 409
 else Заказ уже принят
 A->>P: ROLLBACK
 A-->>C: Переход запрещён
 end
```

## Настройки и эксплуатация

Все значения в [.env.example](.env.example) предназначены для локальной демонстрации. Скопируйте файл в .env для изменений. Используйте отдельные секреты и TLS перед любым внешним доступом.

| Переменная | По умолчанию | Назначение |
|---|---|---|
| API_PORT / RESTAURANT_PORT | 8080 / 8081 | Порты хоста |
| ORDER_TTL | 5m | Срок решения по новым заказам |
| LOG_LEVEL | INFO | DEBUG, INFO, WARN или ERROR |
| REPLAY_SECRET | demo-replay | Расшифровка повторных чеков |
| WEBHOOK_SECRET | demo-sign | Общий ключ кафе и worker |
| STAFF_KEY | demo-staff | Ручной доступ сотрудника |
| GRAFANA_PORT / PROMETHEUS_PORT | 3000 / 9090 | Порты профиля monitoring |

В [Compose](compose.yaml) также задаются DATABASE_URL для каждого процесса, PLATFORM_URL и PARTNER_KEY кафе, WEBHOOK_KEYS воркера в виде JSON-словаря UUID → секрет. Подключение заведения в MVP выполняет оператор через данные БД. Настройки симулятора — SIMULATOR_ACCEPT_DELAY, SIMULATOR_COOKING_DELAY и SIMULATOR_DELIVERY_DELAY (по 200ms), SIMULATOR_REJECT_RATE (0…1, изначально 0) и SIMULATOR_SEED (42).

`make monitoring` запускает [Prometheus](http://localhost:9090/targets) и [Grafana](http://localhost:3000), вход admin / demo-monitor. [System Overview](http://localhost:3000/d/kitchen-system) показывает RPS, ошибки, p95, пул, память и CPU. [Business Overview](http://localhost:3000/d/kitchen-business) показывает переходы, дефицит, время подтверждения, глубину и возраст очереди, попытки и задержку webhook. Счётчики относятся к жизни процесса. После перезапуска долговременное состояние проверяют по БД.

## Разработка и проверка

Нужны Go версии из go.mod, Docker с Linux-контейнерами и Compose v2, GNU Make и POSIX shell. На Windows удобен WSL2. Для race нужен CGO и C-компилятор. Для нагрузки нужен также Python 3, k6 работает в контейнере. При первом запуске генераторов и линтера требуется сеть.

| Команда | Что делает |
|---|---|
| `make help`, `make logs` | Список целей и журналы |
| `make build`, `make fmt`, `make lint` | Сборка, форматирование, golangci-lint 2.16.0 |
| `make generate` | Обе спецификации и SQL. Отдельно generate-api и generate-sql |
| `make migrate-up`, `make seed` | Применить схемы и демоданные |
| `make migrate-down` | Удаляет последний шаг каждой схемы, включая таблицы ресторана. Только для одноразовых данных |
| `make test`, `make test-unit` | Быстрые тесты без контейнеров |
| `make test-integration` | Testcontainers с PostgreSQL, включая 100 покупателей на 5 единиц |
| `make test-e2e` | Отдельный Compose, ручные сценарии, сбой и автоматическая доставка |
| `make test-race` | Обычные тесты с race detector. Для БД выполните `go test -race -count=1 -tags=integration ./tests/integration` |
| `make coverage` | Unit и интеграционные тесты для order, kitchen, outbox, webhook без сгенерированных файлов |
| `make check` | Сборка, unit, lint, vet и валидация Compose |

E2E использует порты 18880 и 18881. Стенды E2E и k6 имеют уникальные имена проектов. При остановке тома сохраняются. В CI дополнительно проверяются чистота генерации, race на PostgreSQL и запуск в Compose. Длительные измерения доступны через ручной workflow.

## Нагрузка и границы MVP

В двух локальных сериях по восемь профилей k6 выполнено 19072 HTTP-запросов без ошибок. После настройки worker в load при пяти VU получено 47,56 RPS и p95 4,99 мс. При массовом создании заказов наблюдаемый максимум очереди уменьшился с 213 до 9, при этом p95 оформления вырос с 18,38 до 23,32 мс. Каталог небольшой, soak ограничен одной минутой.

Подробные параметры и ограничения — в [отчёте k6](docs/load-testing.md). Начните с `make load-smoke`, затем `make load-test`. Остальные цели перечислены в отчёте.

В MVP нет регистрации покупателя, клиентского интерфейса, оплаты, геозон и диспетчеризации. Адрес — свободная строка. Один оператор управляет ключами партнёров. Нет административного интерфейса повторной отправки dead-событий, автоматического согласования проекций после долгого простоя и политики удаления персональных данных. Перед публичным запуском нужны управление секретами, ограничение частоты запросов, резервное копирование и контроль доступа к внутренним метрикам.

При росте сначала измерять ожидание пула, блокировки товаров и возраст outbox. Реплики API ограничиваются общим числом соединений. Worker масштабируется несколькими экземплярами с разными арендами. Для большого каталога стоит сравнить поиск по подстроке с триграммным индексом, для глубоких страниц — курсор с устойчивой сортировкой. Кеш полезен только после измерения повторяемости чтений и определения допустимой давности.

## Как использовался ИИ

ИИ участвовал в составлении плана, разработке, проверках, анализе гонок и подготовке документации. Техническая часть запроса опубликована в [docs/prompt.md](docs/prompt.md). Реализация написана для этого проекта. Сгенерированные адаптеры воспроизводятся через `make generate`. Решения и компромиссы вынесены в [ADR](docs/decisions/README.md).
