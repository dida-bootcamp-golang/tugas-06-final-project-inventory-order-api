-- +goose Up
CREATE TABLE users (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name             VARCHAR(100) NOT NULL CHECK (btrim(name) <> ''),
    email            VARCHAR(254) NOT NULL CHECK (email = lower(btrim(email)) AND email <> ''),
    password_hash    TEXT         NOT NULL,
    is_active        BOOLEAN      NOT NULL DEFAULT TRUE,
    -- Bumped whenever effective permissions, password or status change.
    -- The session middleware compares it with the version stored in the Redis session.
    security_version BIGINT       NOT NULL DEFAULT 1 CHECK (security_version > 0),
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT users_email_key UNIQUE (email)
);

CREATE TABLE roles (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code        VARCHAR(50)  NOT NULL CHECK (code ~ '^[a-z][a-z_]{1,49}$'),
    name        VARCHAR(100) NOT NULL,
    description TEXT         NOT NULL DEFAULT '',
    is_default  BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT roles_code_key UNIQUE (code)
);
-- At most one role is assigned on public registration.
CREATE UNIQUE INDEX roles_single_default_idx ON roles (is_default) WHERE is_default;

CREATE TABLE permissions (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code        VARCHAR(100) NOT NULL CHECK (code ~ '^[a-z_]+\.[a-z_]+$'),
    description TEXT         NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT permissions_code_key UNIQUE (code)
);

CREATE TABLE user_roles (
    user_id     BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id     BIGINT      NOT NULL REFERENCES roles (id) ON DELETE RESTRICT,
    assigned_by BIGINT      REFERENCES users (id) ON DELETE SET NULL,
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX user_roles_role_id_idx ON user_roles (role_id);

CREATE TABLE role_permissions (
    role_id       BIGINT      NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    permission_id BIGINT      NOT NULL REFERENCES permissions (id) ON DELETE RESTRICT,
    granted_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (role_id, permission_id)
);
CREATE INDEX role_permissions_permission_id_idx ON role_permissions (permission_id);

-- +goose Down
DROP TABLE role_permissions;
DROP TABLE user_roles;
DROP TABLE permissions;
DROP TABLE roles;
DROP TABLE users;
