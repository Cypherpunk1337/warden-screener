# Устройство проекта

Локальный скринер криптовалют для одного пользователя, без авторизации. Сервисы на Go общаются через NATS, фронт на Vue 3.

Запуск и применение любых правок: `docker compose up -d --build`, затем http://localhost:8080.

## Карта

| Путь | Назначение |
|------|------------|
| `exchange-clients/` | REST и WebSocket клиенты бирж |
| `services/symbols` | Список инструментов |
| `services/candles` | Свечи |
| `services/metrics` | Объём, NATR, корреляция |
| `services/densities` | Плотности в стакане |
| `services/levels` | Уровни и трендовые линии |
| `services/impulse` | Импульсы и крупные сделки |
| `services/funding` | Фандинг |
| `services/uptick-detector` | Аптики |
| `services/algo-detector` | Алгоритмы в ленте |
| `services/hyperliquid-twap` | TWAP на Hyperliquid |
| `services/alerts` | Алерты и Telegram |
| `services/settings` | Настройки интерфейса |
| `services/rds` | WebSocket для фронта |
| `frontend/` | Интерфейс |
| `config/` | Настройки и пороги сервисов |
| `compose/` | Контейнеры, по файлу на сервис |
| `gateway/Caddyfile` | Маршруты `/api/v1/*` и `/ws` |

## Как текут данные

1. На каждую пару «биржа и рынок» работает свой воркер, пара задаётся в `EXCHANGE` и `MARKET_TYPE`.
2. Воркер пишет результат в базу и публикует событие в NATS: `<канал>.<событие>.<биржа>.<рынок>`.
3. `rds` пересылает события в браузер, историю фронт берёт через REST.

Пропущенные события NATS не повторяет.

## Правила

- Общих интерфейсов для бирж нет. Новая биржа добавляется копированием ближайшей похожей.
- Настройки хранятся в `config/*.env`, адреса бирж в `compose/*.yml`, в код их не вписывать.
- Схема базы меняется только новой миграцией в `services/<сервис>/internal/database/migrations`.
- Запросы истории идут через `services/candles/internal/binance/proxy_client.go`. Он соблюдает лимиты, в обход него биржа забанит IP.
- Новый канал событий подключается в `services/rds/internal/relay/relay.go`, новый маршрут API в `gateway/Caddyfile`.

## Просьбы пользователя

Файл `.env` создавайте из `.env.example` и правьте сами.

| Просьба | Решение |
|---------|---------|
| Добавить биржу | `COMPOSE_PROFILES` в `.env` |
| Убрать биржу | `docker compose down`, изменить `COMPOSE_PROFILES`, запустить снова |
| Подключить Telegram | `TELEGRAM_BOT_TOKEN` и `TELEGRAM_CHAT_ID` в `.env` |
| Добавить прокси | `PROXIES` в `.env` через запятую |
| Занят порт 8080 | `WEB_PORT` в `.env` |
| Изменить чувствительность | Пороги в `config/<сервис>.env` |
| Снизить нагрузку | Убрать лишние биржи или остановить ненужный воркер через `docker compose stop` |

## Если что-то не работает

- Причину ищите в `docker compose ps -a` и `docker compose logs <сервис>`. `migrate` со статусом `Exited (0)` — норма.
- Нет уровней: история ещё грузится, дождитесь `backfill complete` в логах `candles-binance-futures`.
- `418` или `429` в логах: биржа ограничила IP. Подождите, частые перезапуски продлевают ограничение.
- `no such host`: биржа недоступна из сети пользователя.
- `no working proxies`: прокси не работают, запросы идут напрямую.
- `docker compose down -v` удаляет все данные, выполняйте только с согласия пользователя.

## Проверка

```sh
GOEXPERIMENT=jsonv2 go vet ./... && GOEXPERIMENT=jsonv2 go test ./...
cd frontend && npm ci && npm run typecheck && npm run build
```
