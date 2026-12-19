-- GAUS schema. Price is whole som (BIGINT); NULL means "price on request".

CREATE TABLE settings (
    key        text PRIMARY KEY,
    value      jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE facets (
    key        text PRIMARY KEY,
    label      text NOT NULL,
    sort_order int NOT NULL DEFAULT 0,
    "values"   jsonb NOT NULL DEFAULT '[]'
);

CREATE TABLE media (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    seed_key   text UNIQUE,
    sha256     text NOT NULL UNIQUE,
    dir        text NOT NULL,
    width      int NOT NULL CHECK (width > 0),
    height     int NOT NULL CHECK (height > 0),
    color      text,
    frame      jsonb,
    alt        text NOT NULL DEFAULT '',
    variants   jsonb NOT NULL DEFAULT '[]',
    src        text NOT NULL,
    original   text NOT NULL,
    is_demo    boolean NOT NULL DEFAULT false,
    status     text NOT NULL DEFAULT 'published' CHECK (status IN ('draft','published','archived')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE categories (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug        text NOT NULL UNIQUE,
    name        text NOT NULL,
    h1          text NOT NULL,
    lead        text NOT NULL DEFAULT '',
    advice      text[] NOT NULL DEFAULT '{}',
    purpose     text CHECK (purpose IN ('apartment','house','other')),
    cover_media uuid REFERENCES media(id) ON DELETE SET NULL,
    sort_order  int NOT NULL DEFAULT 0,
    seo_title   text,
    seo_description text,
    is_demo     boolean NOT NULL DEFAULT false,
    status      text NOT NULL DEFAULT 'published' CHECK (status IN ('draft','published','archived')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE products (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug        text NOT NULL UNIQUE,
    sku         text NOT NULL DEFAULT '',
    name        text NOT NULL,
    kind        text NOT NULL DEFAULT 'Входная дверь',
    tagline     text NOT NULL DEFAULT '',
    lead        text NOT NULL DEFAULT '',
    story       text[] NOT NULL DEFAULT '{}',
    purposes    text[] NOT NULL DEFAULT '{}',
    price_som   bigint CHECK (price_som > 0),
    price_kind  text NOT NULL DEFAULT 'from' CHECK (price_kind IN ('from','exact')),
    cover_media          uuid REFERENCES media(id) ON DELETE SET NULL,
    cover_interior_media uuid REFERENCES media(id) ON DELETE SET NULL,
    elevation   jsonb,
    facets      jsonb NOT NULL DEFAULT '{}',
    sizes       jsonb,
    price_includes text[] NOT NULL DEFAULT '{}',
    price_extras   text[] NOT NULL DEFAULT '{}',
    price_factors  text[] NOT NULL DEFAULT '{}',
    order_terms jsonb NOT NULL DEFAULT '[]',
    warranty    text,
    seo_title   text,
    seo_description text,
    sort_order  int NOT NULL DEFAULT 0,
    published_at timestamptz,
    is_demo     boolean NOT NULL DEFAULT false,
    status      text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','archived')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX products_status_sort ON products (status, sort_order);

-- Slugs of products and categories share /catalog/{slug}/; reserved words are rejected.
CREATE FUNCTION check_catalog_slug() RETURNS trigger AS $$
BEGIN
    IF NEW.slug IN ('page','sravnenie','izbrannoe','bronirovannye') THEN
        RAISE EXCEPTION 'slug_reserved' USING ERRCODE = '23505';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtext('gaus_catalog_slug'));
    IF TG_TABLE_NAME = 'products' THEN
        IF EXISTS (SELECT 1 FROM categories WHERE slug = NEW.slug) THEN
            RAISE EXCEPTION 'slug_taken' USING ERRCODE = '23505';
        END IF;
    ELSE
        IF EXISTS (SELECT 1 FROM products WHERE slug = NEW.slug) THEN
            RAISE EXCEPTION 'slug_taken' USING ERRCODE = '23505';
        END IF;
    END IF;
    RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER products_slug BEFORE INSERT OR UPDATE OF slug ON products FOR EACH ROW EXECUTE FUNCTION check_catalog_slug();
CREATE TRIGGER categories_slug BEFORE INSERT OR UPDATE OF slug ON categories FOR EACH ROW EXECUTE FUNCTION check_catalog_slug();

CREATE TABLE finishes (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    fid        text NOT NULL,
    side       text NOT NULL CHECK (side IN ('exterior','interior')),
    name       text NOT NULL,
    swatch     text NOT NULL DEFAULT '#888888',
    material   text,
    description text,
    media_id   uuid REFERENCES media(id) ON DELETE SET NULL,
    sort_order int NOT NULL DEFAULT 0,
    UNIQUE (product_id, fid)
);

CREATE TABLE variants (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    vid        text NOT NULL,
    exterior_fid text NOT NULL,
    interior_fid text NOT NULL,
    sku        text,
    price_som  bigint CHECK (price_som > 0),
    price_kind text NOT NULL DEFAULT 'from' CHECK (price_kind IN ('from','exact')),
    is_default boolean NOT NULL DEFAULT false,
    sort_order int NOT NULL DEFAULT 0,
    UNIQUE (product_id, vid),
    UNIQUE (product_id, exterior_fid, interior_fid),
    FOREIGN KEY (product_id, exterior_fid) REFERENCES finishes(product_id, fid) ON DELETE CASCADE ON UPDATE CASCADE,
    FOREIGN KEY (product_id, interior_fid) REFERENCES finishes(product_id, fid) ON DELETE CASCADE ON UPDATE CASCADE
);
CREATE UNIQUE INDEX variants_one_default ON variants (product_id) WHERE is_default;

CREATE TABLE specs (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    grp        text NOT NULL,
    label      text NOT NULL,
    value      text NOT NULL,
    sort_order int NOT NULL DEFAULT 0
);

CREATE TABLE hardware (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    name       text NOT NULL,
    description text,
    media_id   uuid REFERENCES media(id) ON DELETE SET NULL,
    sort_order int NOT NULL DEFAULT 0
);

CREATE TABLE product_media (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    media_id   uuid NOT NULL REFERENCES media(id) ON DELETE CASCADE,
    angle      text NOT NULL CHECK (angle IN ('exterior','interior','detail','installed')),
    sort_order int NOT NULL DEFAULT 0,
    UNIQUE (product_id, media_id, angle)
);

CREATE TABLE product_alternatives (
    product_id     bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    alt_product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    difference     text NOT NULL DEFAULT '',
    sort_order     int NOT NULL DEFAULT 0,
    PRIMARY KEY (product_id, alt_product_id),
    CHECK (product_id <> alt_product_id)
);

CREATE TABLE product_faq (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    q          text NOT NULL,
    a          text NOT NULL,
    sort_order int NOT NULL DEFAULT 0
);

CREATE TABLE services (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug       text NOT NULL UNIQUE,
    name       text NOT NULL,
    h1         text NOT NULL,
    lead       text NOT NULL DEFAULT '',
    sections   jsonb NOT NULL DEFAULT '[]',
    territory  text,
    price_note text,
    includes   text[] NOT NULL DEFAULT '{}',
    prepare    text[] NOT NULL DEFAULT '{}',
    confirmed  boolean NOT NULL DEFAULT false,
    cover_media uuid REFERENCES media(id) ON DELETE SET NULL,
    sort_order int NOT NULL DEFAULT 0,
    seo_title  text,
    seo_description text,
    is_demo    boolean NOT NULL DEFAULT false,
    status     text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','archived')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE projects (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug       text NOT NULL UNIQUE,
    title      text NOT NULL,
    object_type text NOT NULL DEFAULT 'apartment' CHECK (object_type IN ('apartment','house','other')),
    area       text,
    cover_media uuid REFERENCES media(id) ON DELETE SET NULL,
    product_id bigint REFERENCES products(id) ON DELETE SET NULL,
    year       int,
    task       text NOT NULL DEFAULT '',
    solution   text NOT NULL DEFAULT '',
    finishes   text,
    sort_order int NOT NULL DEFAULT 0,
    seo_title  text,
    seo_description text,
    is_demo    boolean NOT NULL DEFAULT false,
    status     text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','archived')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE project_media (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    media_id   uuid NOT NULL REFERENCES media(id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('before','after')),
    sort_order int NOT NULL DEFAULT 0,
    UNIQUE (project_id, media_id, kind)
);

CREATE TABLE articles (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug       text NOT NULL UNIQUE,
    title      text NOT NULL,
    lead       text NOT NULL DEFAULT '',
    cover_media uuid REFERENCES media(id) ON DELETE SET NULL,
    published_at timestamptz NOT NULL DEFAULT now(),
    reading_minutes int NOT NULL DEFAULT 1,
    body       jsonb NOT NULL DEFAULT '[]',
    related_slugs text[] NOT NULL DEFAULT '{}',
    seo_title  text,
    seo_description text,
    is_demo    boolean NOT NULL DEFAULT false,
    status     text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','archived')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE reviews (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    seed_key   text UNIQUE,
    author     text NOT NULL,
    text       text NOT NULL,
    source     text NOT NULL DEFAULT '',
    source_url text,
    review_date date,
    verified   boolean NOT NULL DEFAULT false,
    sort_order int NOT NULL DEFAULT 0,
    is_demo    boolean NOT NULL DEFAULT false,
    status     text NOT NULL DEFAULT 'published' CHECK (status IN ('draft','published','archived')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE leads (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    idempotency_key uuid NOT NULL UNIQUE,
    kind            text NOT NULL CHECK (kind IN ('calc','help','similar','callback')),
    object_type     text CHECK (object_type IN ('apartment','house','other')),
    width_mm        int CHECK (width_mm BETWEEN 300 AND 4000),
    height_mm       int CHECK (height_mm BETWEEN 300 AND 4000),
    size_unknown    boolean NOT NULL DEFAULT false,
    product_slug    text,
    exterior_finish_id text,
    interior_finish_id text,
    project_slug    text,
    name            text,
    phone           text NOT NULL,
    comment         text,
    page_path       text NOT NULL DEFAULT '',
    admin_note      text,
    is_demo         boolean NOT NULL DEFAULT false,
    status          text NOT NULL DEFAULT 'new' CHECK (status IN ('new','in_progress','done','spam')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX leads_status_created ON leads (status, created_at DESC);

-- anonymous counters, no personal data
CREATE TABLE events (
    day          date NOT NULL,
    type         text NOT NULL,
    product_slug text NOT NULL DEFAULT '',
    count        bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (day, type, product_slug)
);

CREATE TABLE admin_users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email         text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    is_active     boolean NOT NULL DEFAULT true,
    last_login    timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE admin_sessions (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE,
    csrf       text NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE audit_log (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_email text NOT NULL,
    action     text NOT NULL,
    entity     text NOT NULL,
    entity_id  text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);
