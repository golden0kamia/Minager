-- 001 : schéma initial (MVP). Les hypertables TimescaleDB viendront au jalon 2.

CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('admin', 'moderator', 'viewer')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash BYTEA PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    csrf       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX sessions_user_idx ON sessions(user_id);

CREATE TABLE agents (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL UNIQUE,
    hostname      TEXT NOT NULL DEFAULT '',
    os            TEXT NOT NULL DEFAULT '',
    arch          TEXT NOT NULL DEFAULT '',
    cpus          INT NOT NULL DEFAULT 0,
    mem_total_mb  BIGINT NOT NULL DEFAULT 0,
    agent_version TEXT NOT NULL DEFAULT '',
    runtime       TEXT NOT NULL DEFAULT '',
    cert_serial   TEXT,          -- NULL tant que l'agent n'est pas enrôlé
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    enrolled_at   TIMESTAMPTZ,
    last_seen     TIMESTAMPTZ
);

CREATE TABLE enroll_tokens (
    secret_hash BYTEA PRIMARY KEY,
    agent_id    TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ
);

CREATE TABLE servers (
    id           TEXT PRIMARY KEY,
    agent_id     TEXT NOT NULL REFERENCES agents(id) ON DELETE RESTRICT,
    name         TEXT NOT NULL UNIQUE,
    type         TEXT NOT NULL CHECK (type IN ('paper', 'purpur', 'fabric')),
    mc_version   TEXT NOT NULL,
    memory_mb    INT NOT NULL CHECK (memory_mb >= 512),
    port         INT NOT NULL CHECK (port BETWEEN 1 AND 65535),
    java_image   TEXT NOT NULL DEFAULT '',
    jvm_flags    TEXT[] NOT NULL DEFAULT '{}',
    auto_restart BOOLEAN NOT NULL DEFAULT false,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (agent_id, port)
);
