-- +goose Up
CREATE SEQUENCE order_number_seq;

CREATE TABLE orders (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_number VARCHAR(30) NOT NULL
                 DEFAULT 'SO-' || to_char(now() AT TIME ZONE 'UTC', 'YYYYMMDD') || '-' || lpad(nextval('order_number_seq')::text, 6, '0'),
    customer_id  BIGINT      NOT NULL REFERENCES customers (id) ON DELETE RESTRICT,
    created_by   BIGINT      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    status       VARCHAR(20) NOT NULL DEFAULT 'confirmed' CHECK (status IN ('confirmed', 'completed', 'cancelled')),
    total_amount BIGINT      NOT NULL CHECK (total_amount >= 0),
    notes        TEXT        NOT NULL DEFAULT '',
    ordered_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT orders_order_number_key UNIQUE (order_number),
    CONSTRAINT orders_status_timestamps_chk CHECK (
        (status = 'cancelled') = (cancelled_at IS NOT NULL)
        AND (status = 'completed') = (completed_at IS NOT NULL))
);
CREATE INDEX orders_customer_id_idx ON orders (customer_id);
CREATE INDEX orders_created_by_idx ON orders (created_by);
CREATE INDEX orders_status_ordered_at_idx ON orders (status, ordered_at DESC);

CREATE TABLE order_items (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id   BIGINT  NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    product_id BIGINT  NOT NULL REFERENCES products (id) ON DELETE RESTRICT,
    quantity   INTEGER NOT NULL CHECK (quantity > 0),
    -- Price snapshot taken from products.price inside the order transaction.
    unit_price BIGINT  NOT NULL CHECK (unit_price >= 0),
    subtotal   BIGINT  NOT NULL CHECK (subtotal = quantity * unit_price),
    CONSTRAINT order_items_order_product_key UNIQUE (order_id, product_id)
);
CREATE INDEX order_items_product_id_idx ON order_items (product_id);

CREATE TABLE order_status_histories (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id    BIGINT      NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    from_status VARCHAR(20) CHECK (from_status IN ('confirmed', 'completed', 'cancelled')),
    to_status   VARCHAR(20) NOT NULL CHECK (to_status IN ('confirmed', 'completed', 'cancelled')),
    reason      TEXT        NOT NULL DEFAULT '',
    changed_by  BIGINT      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    changed_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX order_status_histories_order_id_idx ON order_status_histories (order_id, changed_at);

-- Append-only stock ledger. products.stock must always equal the sum of quantity_change per product.
CREATE TABLE stock_movements (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id      BIGINT      NOT NULL REFERENCES products (id) ON DELETE RESTRICT,
    order_id        BIGINT      REFERENCES orders (id) ON DELETE RESTRICT,
    type            VARCHAR(20) NOT NULL CHECK (type IN ('stock_in', 'stock_out', 'adjustment', 'sale', 'sale_cancel')),
    quantity_change INTEGER     NOT NULL CHECK (quantity_change <> 0),
    stock_before    INTEGER     NOT NULL CHECK (stock_before >= 0),
    stock_after     INTEGER     NOT NULL CHECK (stock_after >= 0),
    reason          TEXT        NOT NULL DEFAULT '',
    created_by      BIGINT      NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT stock_movements_balance_chk CHECK (stock_after = stock_before + quantity_change),
    CONSTRAINT stock_movements_direction_chk CHECK (
        (type IN ('stock_in', 'sale_cancel') AND quantity_change > 0)
        OR (type IN ('stock_out', 'sale') AND quantity_change < 0)
        OR type = 'adjustment'),
    CONSTRAINT stock_movements_order_link_chk CHECK ((type IN ('sale', 'sale_cancel')) = (order_id IS NOT NULL))
);
CREATE INDEX stock_movements_product_created_idx ON stock_movements (product_id, created_at DESC, id DESC);
-- A sale or its cancellation can be recorded at most once per order line: stock cannot be restored twice.
CREATE UNIQUE INDEX stock_movements_order_once_key ON stock_movements (order_id, product_id, type) WHERE order_id IS NOT NULL;

-- +goose Down
DROP TABLE stock_movements;
DROP TABLE order_status_histories;
DROP TABLE order_items;
DROP TABLE orders;
DROP SEQUENCE order_number_seq;
