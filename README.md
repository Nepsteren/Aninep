# Aninep — локальный MVP каталога анимации

## Запуск
1. (Необязательно) скопируйте `.env.example` в `.env`, чтобы переопределить настройки.
2. Запустите одной командой: `docker compose up --build` (образ Nginx сам собирает React/Vite frontend).
4. Откройте http://localhost:8088. API health: http://localhost:8088/api/health

Создать локальные тестовые HLS-потоки можно командой `bash scripts/make_hls.sh` (если `sample.mp4` отсутствует, FFmpeg создаст тестовый видеоряд). Для своего файла: `bash scripts/make_hls.sh sample.mp4 media/sample`. Видеофайлы намеренно не включены в репозиторий.

## Структура
- `backend/`: Go + chi + pgxpool + zap + JWT + bcrypt, goose SQL-миграции встраиваются из `internal/db/migrations` и применяются при старте.
- `frontend/`: React/Vite/TS, hls.js и нативный video.
- `media/`: локальные плейсхолдеры постеров и место под HLS.
- `deploy/nginx.conf`: SPA, `/api` reverse proxy и CORS для HLS.

## Демонстрационные ограничения
`POST /api/billing/mock-webhook` открыт намеренно только как локальный mock endpoint. Не публикуйте его в интернет: в реальном биллинге обязательны проверка подписи провайдера, авторизация webhook, сверка суммы/валюты/заказа и аудит. `JWT_SECRET` обязательно замените. Для production также нужны rate limiting, secure cookie за HTTPS, CSRF-защита, валидация входных данных и ограничение CORS.

Mock webhook:
`curl -X POST http://localhost:8088/api/billing/mock-webhook -H 'Content-Type: application/json' -d '{"payment_id":"local-001","user_id":1,"days":30,"amount_rub":199}'`

Регистрация:
`curl -i -X POST http://localhost:8088/api/auth/register -H 'Content-Type: application/json' -d '{"email":"you@example.test","username":"you","password":"at-least-8"}'`

Схема соответствует запрошенным сущностям; сиды создают четыре тайтла, жанры, студии, серии и варианты. Комментарии добавляются пользователями через API после регистрации.
