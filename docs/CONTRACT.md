# GAUS — общий контракт

Владелец документа — ведущий. Менять контракт, маршруты и общие файлы может только ведущий. Агенты сообщают о нужных изменениях в отчёте.

## 1. Архитектура

```
браузер ──► Caddy :8080 ──┬─ /api/*, /admin*  ──► Go API :8081 ──► PostgreSQL 16
                          ├─ /media/*         ──► файлы тома media (immutable), иначе Go
                          └─ всё остальное    ──► Astro SSR (node) :4321 ──► Go API (внутренняя сеть)
```

- Публичные страницы рендерит Astro на сервере. Данные каталога всегда есть в первом HTML, пересобирать сайт менеджеру не нужно.
- Публичное чтение (`GET /api/v1/*`), приём заявок (`POST /api/v1/leads`, `/events`) и администрирование (`/admin*`, сессия и CSRF) разделены на уровне маршрутов и прав.
- Режим сайта: `SITE_MODE=demo|public`. Демо-записи (`is_demo=true`) видны только в demo. Demo всегда `noindex`. Индексацию в public включает `SITE_INDEXABLE=true`.
- Разработка фронтенда без API: `API_MODE=fixtures` (данные из `seed/base.json` и `demo/seed.json`).

## 2. Данные

Единственный источник типов — `web/src/lib/types.ts`. Go-структуры в `api/internal/model` повторяют его один в один, JSON в camelCase.

- Цена: целые сомы (`BIGINT`), `price = null` означает «Цена по запросу». Значение 0 API отклоняет. `kind: 'from' | 'exact'`.
- `Offer` в JSON-LD формируется только для подтверждённой точной цены конкретного варианта.
- Slug товаров и категорий живут в общем пространстве `/catalog/{slug}/`. Уникальность проверяет БД (общая таблица или триггер) и админка. Зарезервированы `page`, `sravnenie`, `izbrannoe`, `bronirovannye`.
- Совместимость отделок задаётся явным списком `variants`. Выбрать можно только комбинацию из этого списка.
- Медиа: `Media.variants` — AVIF и WebP по ширинам `320, 480, 640, 800, 1080, 1440, 1920` (не больше оригинала), `color` — средний цвет, `frame` — рамка двери для совмещения сторон.

## 3. Маршруты сайта

| URL | Страница | Индекс | Владелец |
|---|---|---|---|
| `/` | Главная | да | design |
| `/catalog/` | Каталог (+ `?purpose=&color=&material=&construction=&opening=&price=&sort=&page=`) | да; с параметрами фильтра — `noindex,follow`, canonical на `/catalog/` | catalog |
| `/catalog/{category}/` | `dlya-kvartiry`, `dlya-doma` | да, если есть модели; иначе 404 | catalog |
| `/catalog/{product}/` | Модель (`?ext=&int=` — выбранная отделка, `?view=exterior|interior|detail` — начальный ракурс; canonical без параметров) | да; `archived` → 410 + noindex + альтернативы; `draft` → 404 | catalog |
| `/catalog/bronirovannye/` | 301 → `/catalog/` (все двери GAUS бронированные) | — | lead |
| `/sravnenie/?ids=a,b,c` | Сравнение до трёх моделей | noindex | catalog |
| `/izbrannoe/?ids=…` | Избранное и ссылка на подборку | noindex | catalog |
| `/raschet/?model=&ext=&int=&project=&help=1` | Расчёт в три шага | noindex | catalog |
| `/uslugi/`, `/uslugi/na-zakaz/`, `/uslugi/{slug}/` | Услуги. Неподтверждённые есть только в demo | да | design |
| `/raboty/`, `/raboty/{slug}/` | Работы и проект | да | design |
| `/o-kompanii/`, `/garantiya/`, `/kontakty/` | Компания, гарантия, контакты | да | design |
| `/stati/`, `/stati/{slug}/` | Статьи и шаблон статьи | да | design |
| `/politika-konfidencialnosti/` | Политика обработки данных | да | design |
| `/404` | Не найдено (реальный статус 404) | noindex | design |
| `/sitemap.xml`, `/robots.txt` | По режиму: в demo — `Disallow: /` и пустой sitemap | — | lead |
| `/admin/…` | Админка (Go, server-rendered) | noindex, закрыта | backend |

Пустые разделы не публикуются. Если данных нет, секция или страница не выводится, а ссылки на неё убираются.

## 4. API (Go, `/api/v1`)

Чтение (JSON, `Cache-Control: public, max-age=0, must-revalidate`, ETag):

| Метод и путь | Ответ |
|---|---|
| `GET /api/v1/health` | `{ ok, db }` — для проверки готовности |
| `GET /api/v1/settings` | `SiteSettings` (`mode`, `indexable`, `siteUrl` из окружения, остальное из БД) |
| `GET /api/v1/catalog` | `CatalogResponse` — только `published`, по `sortOrder` |
| `GET /api/v1/products/{slug}[?preview=token]` | `Product` (`published` или `archived`); `draft` — только с валидным токеном предпросмотра; иначе 404 |
| `GET /api/v1/products?slugs=a,b,c` | `ProductCard[]`, до 24 штук, включая `archived` |
| `GET /api/v1/services`, `/services/{slug}` | `Service[]`, `Service`. В public — только `confirmed && !isDemo` |
| `GET /api/v1/projects`, `/projects/{slug}` | `ProjectCard[]`, `Project` |
| `GET /api/v1/articles`, `/articles/{slug}` | `ArticleCard[]`, `Article` |
| `GET /api/v1/reviews` | `Review[]`. В public — только `verified` |
| `GET /api/v1/sitemap` | `{ path, lastmod }[]` — только индексируемые публичные URL |

Запись:

| Метод и путь | Правила |
|---|---|
| `POST /api/v1/leads` | `LeadInput`, только `application/json`, тело до 16 КБ, проверка `Origin` = `SITE_URL`, honeypot `website`, ограничение 5 в минуту и 30 в сутки с IP. Ответы: `201 LeadCreated`, повтор того же `idempotencyKey` — `200` и `duplicate: true`, `422 ApiError` с `fields`, `429`, `413`, `415`. Телефон нормализуется в `+996XXXXXXXXX` (принимаются `0XXX…`, `996…`, `+996…`, другие страны — в формате E.164). В логи попадают только `id` и `kind`, без телефона и имени |
| `POST /api/v1/events` | `EventInput` → `204`. Анонимные счётчики без персональных данных. Клик по WhatsApp — это событие, а не заявка |

Ошибки всегда приходят в форме `ApiError` с русским `message`.

## 5. Админка

- `/admin/login`: сессия в cookie `gaus_admin` (`HttpOnly`, `SameSite=Strict`, `Secure` при HTTPS, путь `/admin`), CSRF-токен во всех формах, хеш пароля argon2id, ограничение попыток входа.
- Первый администратор создаётся только командой `gaus-api admin create --email …`, пароль вводится без эха или передаётся через `--password-stdin`. Стандартного пароля нет.
- Разделы: модели (поля, отделки, варианты и цены, характеристики, фурнитура, фото по ракурсам, альтернативы, SEO, статусы draft / published / archived, предпросмотр), категории, услуги, проекты, статьи, отзывы, настройки (контакты, WhatsApp, часы работы, адрес и его подтверждение, вопросы главной), заявки со статусами `new / in_progress / done / spam`, медиатека.
- Предпросмотр черновика: `/catalog/{slug}/?preview=<HMAC(kind:slug:exp)>`, токен живёт 1 час.

## 6. Общие клиентские хранилища

- `localStorage['gaus:favorites']` — JSON-массив slug, не больше 24.
- `localStorage['gaus:compare']` — не больше 3 slug.
- `sessionStorage['gaus:calc']` — черновик расчёта без отправленного телефона.
- События `window`: `gaus:favorites-change`, `gaus:compare-change`. API — `web/src/scripts/store.ts`.
- Персональные данные никогда не пишутся в URL, localStorage и аналитику.

## 7. Галерея двух сторон (контракт gaus-motion)

Корень — `[data-door-gallery]`. Внутри: сцена `[data-dg-stage]` с кадрами `[data-dg-frame=key]`, элементы управления `[data-dg-target=key]` (`role=tab` и `aria-controls`, либо `aria-pressed`, либо `aria-current`), подписи `[data-dg-caption=key]`, зависимые элементы `[data-dg-label-for=key]`. На корне генерируется событие `door:change` с `{ key }`. Компонент — `components/motion/DoorStage.astro`, контроллер — `scripts/door-gallery.ts`.

## 8. Владельцы файлов

| Владелец | Файлы |
|---|---|
| lead | `web/{package.json,package-lock.json,astro.config.mjs,tsconfig.json}`, `web/src/lib/{types,api,format,routes,seo}.ts`, `web/src/styles/*`, `web/src/layouts/Base.astro`, `web/src/middleware.ts`, `web/src/components/brand/*`, `web/src/components/ui/{Picture,Icon}.astro`, `web/src/scripts/store.ts`, `web/src/pages/{sitemap.xml,robots.txt}.ts`, `web/src/pages/dev-media/*`, `docker-compose.yml`, `Caddyfile`, `Makefile`, `.env.example`, `README.md`, `docs/*`, `seed/*`, `demo/*` |
| gaus-design | `web/src/components/layout/*`, `web/src/components/home/*`, `web/src/components/content/*`, страницы: `index`, `uslugi/**`, `raboty/**`, `o-kompanii`, `garantiya`, `kontakty`, `stati/**`, `politika-konfidencialnosti`, `404`, `500` |
| gaus-catalog | `web/src/components/catalog/*`, `web/src/lib/catalog.ts`, `web/src/scripts/{catalog,configurator,calc,lead,compare-page,favorites-page}.ts`, страницы: `catalog/**`, `sravnenie`, `izbrannoe`, `raschet`, `web/tests/*` |
| gaus-motion | `web/src/components/motion/*`, `web/src/scripts/door-gallery.ts`, `web/src/scripts/motion/*` |
| gaus-backend | `api/**` (Go, миграции, шаблоны админки, Dockerfile API), `docs/API.md` |

Общие правила:

- Зависимости, lock-файлы, конфиги сборки и Docker меняет только ведущий. Нужна библиотека — укажи её в отчёте.
- Клиентский JS пишется на чистом TypeScript в `<script>` или `scripts/*.ts`, без UI-фреймворков и гидратации целых страниц. Бюджет — до 12 КБ gzip на страницу, не считая модуля галереи.
- Цвета, шрифты, отступы, длительности и easing берутся только из `tokens.css`.
- Текст интерфейса — по-русски, без восклицательных знаков, без точек в кнопках и подписях, без выдуманных фактов.
- Курсив Lora — только для одного акцентного слова или строки. Латунные eyebrow — не больше одного на экран.
- Иконки берутся из `components/ui/Icon.astro`, без эмодзи.
