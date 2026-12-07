-- Postgres es la fuente de verdad: las reglas que no se pueden romper viven acá,
-- no solo en el código, así valen aunque lleguen dos pedidos a la vez.
CREATE TABLE channels (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL UNIQUE CHECK (name = lower(name) AND name !~ '\s'),
    created_by text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- "user" va entre comillas porque es palabra reservada.
CREATE TABLE channel_members (
    channel_id uuid NOT NULL REFERENCES channels (id),
    "user"     text NOT NULL,
    joined_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (channel_id, "user")
);

CREATE TABLE messages (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id uuid NOT NULL REFERENCES channels (id),
    "user"     text NOT NULL,
    text       text NOT NULL CHECK (text <> ''),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- El historial siempre se pide por canal y por fecha.
CREATE INDEX messages_channel_created ON messages (channel_id, created_at);
