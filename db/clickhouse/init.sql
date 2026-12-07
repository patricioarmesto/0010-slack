-- Copia de los mensajes para buscar y reportar. Se puede borrar y perder sin
-- perder ningún mensaje: la verdad está en Postgres.
-- Particionar por mes permite descartar historia vieja de a bloques, y ordenar
-- por (date, channel_id) deja juntas las filas que se leen juntas.
CREATE TABLE IF NOT EXISTS slack.messages_report
(
    date       DateTime64(3, 'UTC'),
    message_id UUID,
    channel_id UUID,
    user       String,
    text       String
)
ENGINE = MergeTree()
PARTITION BY toYYYYMM(date)
ORDER BY (date, channel_id);
