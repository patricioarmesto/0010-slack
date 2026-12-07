# ADR-004: Búsqueda en ClickHouse

Estado: aceptado.

## Contexto

Buscar texto y contar mensajes recorre muchas filas. No conviene que compita con
las escrituras del chat.

## Decisión

Un consumer inserta en `messages_report` de a lotes (100 filas o 1 segundo).
`/api/search` y `/api/stats` leen solo de ahí. Postgres sigue siendo la fuente de
verdad: ninguna decisión, como la membresía, consulta ClickHouse.

## Consecuencias

La búsqueda va unos segundos atrasada. Puede haber filas repetidas, que las
consultas descartan por `message_id`. `ILIKE '%…%'` recorre toda la tabla:
alcanza para el ejercicio; con mucho volumen haría falta un índice de texto.
