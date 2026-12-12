# Aninep — каталог аниме

## Запуск
1. Скопируйте `.env.example` в `.env` при необходимости переопределить настройки.
2. Соберите и запустите: `BUILDKIT_PROGRESS=plain docker compose build --pull=false && docker compose up`.
3. Откройте http://localhost:8088. API health: http://localhost:8088/api/health.

Локальные тестовые HLS-потоки можно создать командой `bash scripts/make_hls.sh` (если `sample.mp4` отсутствует, FFmpeg создаст тестовый видеоряд). Для своего файла: `bash scripts/make_hls.sh sample.mp4 media/sample`.

## Структура
- `backend/`: Go + chi + pgxpool + zap + JWT + bcrypt, goose SQL-миграции.
- `frontend/`: React/Vite/TypeScript, hls.js, профиль, каталог с URL-синхронизацией фильтров и GPU-апскейл для Premium.
- `media/`: плейсхолдеры постеров и место под HLS.
- `deploy/nginx.conf`: SPA и reverse proxy `/api`.

## Каталог и профиль
`GET /api/titles` принимает `q`, `genre`, `year_from`, `year_to`, `status`, `format`, `kind`, `studio`, `sort`, `page`, `page_size` и возвращает `items`, `total`, `pages`.
`GET /api/catalog/options` возвращает доступные жанры и студии.
За JWT защищены `GET /api/profile`, `GET /api/history`, а также существующие `/api/me` и endpoints прогресса. История содержит выбранный вариант и позицию, поэтому кнопка «Продолжить» открывает соответствующий тайтл и дорожку.

## Биллинг и production
- `POST /api/billing/mock-webhook` регистрируется только при `ENABLE_MOCK_WEBHOOK=true` и никогда не включается в `APP_ENV=production`.
- `POST /api/billing/webhook` — scaffold проверки HMAC SHA-256 по заголовку `X-Provider-Signature` (`sha256=<hex>`). После проверки подписи требуется адаптировать обработку события под фактическую схему платёжного провайдера; endpoint намеренно не начисляет подписку без этой интеграции.
- При `APP_ENV=production` сервер завершает запуск, если `JWT_SECRET` пустой или содержит демонстрационное значение.
- Для production также нужны HTTPS, secure cookie, CSRF-защита, rate limiting, ограничение CORS и проверка платежного заказа/суммы/валюты.

Mock webhook для локальной разработки (сначала явно включите `ENABLE_MOCK_WEBHOOK=true`):
`curl -X POST http://localhost:8088/api/billing/mock-webhook -H 'Content-Type: application/json' -d '{"payment_id":"local-001","user_id":1,"days":30,"amount_rub":199}'`
