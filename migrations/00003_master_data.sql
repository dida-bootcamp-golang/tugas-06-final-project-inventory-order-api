-- +goose Up
CREATE TABLE categories (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        VARCHAR(100) NOT NULL CHECK (btrim(name) <> ''),
    description TEXT         NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX categories_name_lower_key ON categories (lower(name));

CREATE TABLE products (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sku         VARCHAR(32)  NOT NULL CHECK (sku ~ '^[A-Z0-9][A-Z0-9-]{2,31}$'),
    name        VARCHAR(150) NOT NULL CHECK (btrim(name) <> ''),
    description TEXT         NOT NULL DEFAULT '',
    category_id BIGINT       NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
    -- Money is stored as whole rupiah. No floating point anywhere.
    price       BIGINT       NOT NULL CHECK (price >= 0),
    -- Source of truth for on-hand quantity. Only changed together with a stock_movements row.
    stock       INTEGER      NOT NULL DEFAULT 0 CHECK (stock >= 0),
    is_active   BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT products_sku_key UNIQUE (sku)
);
CREATE INDEX products_category_id_idx ON products (category_id);
CREATE INDEX products_name_lower_idx ON products (lower(name));

CREATE TABLE customers (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       VARCHAR(150) NOT NULL CHECK (btrim(name) <> ''),
    email      VARCHAR(254) CHECK (email = lower(btrim(email))),
    phone      VARCHAR(20)  NOT NULL DEFAULT '',
    address    TEXT         NOT NULL DEFAULT '',
    is_active  BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX customers_email_key ON customers (email) WHERE email IS NOT NULL;
CREATE INDEX customers_name_lower_idx ON customers (lower(name));

-- +goose Down
DROP TABLE customers;
DROP TABLE products;
DROP TABLE categories;
