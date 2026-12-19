# GAUS API (Go) — эндпоинты, админка, окружение

Источник форм JSON — `web/src/lib/types.ts` (camelCase); общие правила — `docs/CONTRACT.md`. Код — `api/`.

## Запуск и команды

```
gaus-api serve                                   # по умолчанию, слушает LISTEN_ADDR
gaus-api migrate up                              # применить SQL-миграции (таблица schema_migrations)
gaus-api seed --base seed/base.json [--demo demo/seed.json --demo-media demo/media]
gaus-api admin create --email me@example.com [--password-stdin]
gaus-api admin reset-password --email me@example.com [--password-stdin]
gaus-api healthcheck                             # exit 0, если GET /api/v1/health = 200 (для Docker)
```

- `seed` идемпотентен: записи ищутся по slug/key и обновляются. Демо-записи получают `is_demo=true`, их фото проходят тот же конвейер, что и загрузки из админки. `settings` из `base.json` записываются только если их ещё нет (дальше ими владеет админка).
- `admin create`: пароль вводится без эха дважды либо читается одной строкой из stdin (`--password-stdin`), не короче 12 символов. Стандартного пароля нет. `reset-password` ещё и закрывает все сессии пользователя.
- Сборка: `CGO_ENABLED=0 go build -tags nodynamic ./cmd/gaus-api`. Тег `nodynamic` обязателен для статичного бинарника: без него модули webp/avif подтягивают purego и бинарник требует `ld.so`.
- Тесты: `TEST_DATABASE_URL=postgres://gaus:gaus_dev_only@127.0.0.1:55432/gaus_test?sslmode=disable go test ./...` (тест полностью пересоздаёт схему `public` указанной базы — не указывайте рабочую).

## Окружение

| Переменная | Назначение |
|---|---|
| `DATABASE_URL` | строка подключения PostgreSQL (обязательна) |
| `SESSION_SECRET` | ≥ 32 байт, подпись токена формы входа; иначе `serve` не стартует |
| `PREVIEW_SECRET` | ≥ 16 байт, HMAC токенов предпросмотра |
| `MEDIA_DIR` | каталог файлов (том), по умолчанию `./media`; в образе `/data/media` |
| `SITE_URL` | канонический origin без `/`; источник `settings.siteUrl` и разрешённый `Origin` форм |
| `SITE_MODE` | `demo` (по умолчанию) или `public` |
| `SITE_INDEXABLE` | `true` включает индексацию, только при `SITE_MODE=public`; в demo всегда `false` |
| `ALLOWED_ORIGINS` | дополнительные `Origin` через запятую (dev: `http://127.0.0.1:4321,http://localhost:4321`) |
| `TRUST_PROXY` | `true` — клиентский IP берётся из последнего элемента `X-Forwarded-For` (ровно один доверенный прокси, Caddy); иначе `RemoteAddr` |
| `LISTEN_ADDR` | по умолчанию `:8081` |
| `MIGRATE_ON_START` | `true` — применить миграции перед стартом |

Секретов по умолчанию нет. В логи не попадают телефоны, имена и query-строки (в них токены предпросмотра): для заявок пишутся только `id` и `kind`.

## Публичное чтение

`GET`, JSON, `Cache-Control: public, max-age=0, must-revalidate`, `ETag` (повтор с `If-None-Match` → `304`). Ответ строится из БД и держится в памяти до 5 секунд либо до изменения из админки.

| Путь | Ответ |
|---|---|
| `/api/v1/health` | `{ok, db}`; `503`, если БД недоступна. `no-store` |
| `/api/v1/settings` | `SiteSettings`. `mode`, `indexable`, `siteUrl` из окружения |
| `/api/v1/catalog` | `CatalogResponse`: опубликованные модели по `sortOrder`, категории, фасеты, `linePriceFromSom` |
| `/api/v1/products/{slug}[?preview=T]` | `Product` (`published` или `archived`); `draft` только с токеном, иначе `404` |
| `/api/v1/products?slugs=a,b,c` | `ProductCard[]`, до 24, включая `archived`, в порядке запроса |
| `/api/v1/services`, `/services/{slug}` | `Service[]`, `Service` |
| `/api/v1/projects`, `/projects/{slug}` | `ProjectCard[]`, `Project` |
| `/api/v1/articles`, `/articles/{slug}` | `ArticleCard[]`, `Article` |
| `/api/v1/reviews` | `Review[]` |
| `/api/v1/sitemap` | `[{path, lastmod}]`; пусто, если сайт не индексируемый |
| `/media/{hash}/{width}.{avif\|webp}` | файлы, `Cache-Control: public, max-age=31536000, immutable`; оригиналы (`/media/_orig/…`) не отдаются |

Режим `public` скрывает все `is_demo`, услуги показывает только с `confirmed`, отзывы только с `verified`. Режим `demo` показывает всё опубликованное. Для услуг, проектов и статей токен предпросмотра работает так же (`kind` = `service`, `project`, `article`). Ответ с валидным токеном — `Cache-Control: private, no-store`; у черновика в `status` приходит `draft`.

Особенности формы:
- Цена: `price = null` — «по запросу». API и БД отвергают `0`.
- `categorySlugs` — категории, у которых `purpose` входит в `purposes` модели.
- `defaultExterior/defaultInterior` — названия отделок основного варианта (иначе первого).
- `alternatives` — только `published`; `projects` — опубликованные работы модели.
- `Media.src` — самый крупный WebP; `variants` — AVIF и WebP по ширинам 320, 480, 640, 800, 1080, 1440, 1920, не больше оригинала (оригинал уже 320 px → одна ширина).

Токен предпросмотра: `{exp}.{hex HMAC-SHA256(PREVIEW_SECRET, "kind:slug:exp")}`, живёт 1 час, привязан к виду и slug. Ссылку выдаёт админка на странице записи: `{SITE_URL}/catalog/{slug}/?preview=TOKEN`.

## Запись

### `POST /api/v1/leads`

Только `Content-Type: application/json`, тело ≤ 16 КБ, неизвестные поля запрещены, нужен заголовок `Origin` из `SITE_URL` или `ALLOWED_ORIGINS`.
Порядок проверок и ответы:

| Код | Когда |
|---|---|
| `415` `unsupported_media_type` | не JSON |
| `403` `forbidden` | нет `Origin` или он чужой |
| `429` `rate_limited` | больше 5 в минуту или 30 в сутки с IP (`Retry-After`) |
| `413` `payload_too_large` | тело больше 16 КБ |
| `422` `validation_failed` | сломанный JSON, неизвестное поле, ошибки полей (`fields`) |
| `201` `LeadCreated` | сохранено; `duplicate:false` |
| `200` `LeadCreated` | тот же `idempotencyKey`: `duplicate:true`, тот же `id` |

Honeypot `website` не пуст → `201` с выдуманным `id`, запись не создаётся. Правила: `idempotencyKey` — UUID; `kind` ∈ calc, help, similar, callback; `objectType` ∈ apartment, house, other или null; `widthMm`, `heightMm` — 300…4000 (при `sizeUnknown:true` размеры отбрасываются); `productSlug` должен существовать; `exteriorFinishId` + `interiorFinishId` — вариант этой модели (иначе `422` на `interiorFinishId`); `projectSlug` — существующая работа; `name` ≤ 80, `comment` ≤ 1000 символов; `consent` обязан быть `true`; `pagePath` начинается с `/` (query и `#` отбрасываются).
Телефон → `+996XXXXXXXXX`: принимаются `0551 75 45 43`, `551754543`, `996551754543`, `+996 551 75 45 43`; иные страны — E.164.

```
POST /api/v1/leads
{"idempotencyKey":"3f2b8a1e-5c6d-4e7f-8a9b-0c1d2e3f4a5b","kind":"calc","objectType":"house","widthMm":1000,"heightMm":2100,
 "sizeUnknown":false,"productSlug":"gran-g01","exteriorFinishId":"grafit-relef","interiorFinishId":"dub-svetlyj","projectSlug":null,
 "name":"Иван","phone":"0551 75 45 43","comment":null,"consent":true,"pagePath":"/raschet/","website":""}
→ 201 {"id":"…","status":"received","duplicate":false}
→ 422 {"error":"validation_failed","message":"Проверьте поля формы","fields":{"phone":"Проверьте номер телефона"}}
```

Для dev-запросов с другого порта сервер отвечает на `OPTIONS` (CORS только для разрешённых `Origin`).

### `POST /api/v1/events`
`{type, productSlug, pagePath}`, `type` ∈ whatsapp_click, phone_click, copy_text, calc_start, calc_step. Те же проверки JSON/`Origin`, лимит 120 в минуту. Ответ `204`, в БД — только счётчик по дню, типу и модели.

## Ошибки

Всегда `ApiError`: `{error, message, fields?}`. Коды: `validation_failed` (422), `forbidden` (403), `not_found` (404), `unsupported_media_type` (415), `payload_too_large` (413), `rate_limited` (429), `internal` (500, подробности только в журнале).

## Админка `/admin`

Go, `html/template`, русский интерфейс, без внешних ресурсов. Заголовки: `Cache-Control: no-store`, `X-Frame-Options: DENY`, `X-Robots-Tag: noindex, nofollow`, строгий CSP.

- Вход: `/admin/login`, argon2id (m=64 МиБ, t=3, p=2), 5 неудачных попыток за 15 минут блокируют вход по IP и по почте (`429`). Форма входа защищена подписанным токеном.
- Сессия: случайный токен 32 байта, в БД только SHA-256, cookie `gaus_admin` (`HttpOnly`, `SameSite=Strict`, `Path=/admin`, `Secure` при https), срок 12 часов. У сессии свой CSRF-токен: он во всех формах (`csrf`), POST без него — `403`. Гость на любой странице `/admin/…` получает `303` на `/admin/login`.
- Разделы: заявки, модели, категории, услуги, проекты, статьи, отзывы, медиатека, настройки. У моделей — все поля контракта: отделки, варианты с ценами (пустая цена — «по запросу»), характеристики, фурнитура, «в цене / отдельно / факторы» по строке, условия, гарантия, FAQ, альтернативы, SEO, размеры, схема двери, фото по ракурсам с загрузкой, alt, порядком и рамкой, обложки. Кнопки: «Сохранить черновик» / «Сохранить», «Опубликовать», «Снять с публикации», «В архив», «Предпросмотр». Для публикации нужны описание и хотя бы один вариант.
- Slug у записи после создания не меняется. Slug моделей и категорий общие: коллизии отвергают и админка, и триггер БД; `page`, `sravnenie`, `izbrannoe`, `bronirovannye` зарезервированы.
- Статья: `## ` — h2, `- ` — список, `1. ` — нумерованный, `> ` — совет, `![подпись](media:UUID)` — фото, абзацы — через пустую строку. Услуга: `## ` — раздел, `- ` — пункты списка.
- Телефоны заявок видны только в разделе «Заявки».
- Все записи действий пишутся в `audit_log` (без персональных данных).

## Медиа

Загрузка: multipart, ≤ 20 МБ на файл, проверка по сигнатуре (JPEG, PNG, WebP), ≤ 40 Мп; SVG и всё остальное отклоняются. Конвейер: декод, поворот по EXIF, удаление метаданных (перекодирование), средний цвет, Lanczos, AVIF (качество 58, speed 8) и WebP (качество 80) по ширинам 320…1920 в `MEDIA_DIR/{sha256[:32]}/{width}.{avif|webp}`; оригинал — в `MEDIA_DIR/_orig/{sha256}.{ext}` (в Caddy закройте `/media/_orig/*`, Go его не отдаёт). Один и тот же файл не создаёт дубль. Записи пишутся атомарно (tmp + rename), том переживает перезапуск.

Время на 4000×3000 JPEG (1,5 МБ, 3 параллельных кодировщика, 4 ядра): WebP 1920 — 1,4 с, AVIF 1080 — 2,4 с, AVIF 1440 — 4,2 с, AVIF 1920 — 4,1 с, весь набор — 5,3 с. Порог 8 с не превышен, поэтому AVIF делается на всех ширинах (константа `media.AVIFMaxWidth`).

## Таблицы

`settings`, `facets`, `media`, `categories`, `products`, `finishes`, `variants` (UNIQUE product+ext+int, один основной), `specs`, `hardware`, `product_media`, `product_alternatives`, `product_faq`, `services`, `projects`, `project_media`, `articles`, `reviews`, `leads`, `events`, `admin_users`, `admin_sessions`, `audit_log`, `schema_migrations`. Везде `is_demo`, `status`, `created_at/updated_at` там, где запись правится. `price_som BIGINT NULL CHECK (price_som > 0)` + `price_kind`.
