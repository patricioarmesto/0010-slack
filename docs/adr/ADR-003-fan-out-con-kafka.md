# ADR-003: Fan-out con Kafka

Estado: aceptado.

## Contexto

Un mensaje nuevo tiene que llegar a las conexiones del canal y a la copia de
búsqueda. Si la API hiciera ambas cosas dentro del request, un destino lento la
frenaría.

## Decisión

La API guarda en Postgres y publica en `messages.events`, con el canal como
clave. Dos consumer groups leen el topic: `fanout` reparte por WebSocket a quienes
tienen abierto el canal y `reporter` inserta en ClickHouse.

El orden importa: primero la fuente de verdad, después el anuncio.

## Consecuencias

La entrega es "al menos una vez" y quien consume tolera repetidos. Si la
publicación falla, la API responde 201 igual: el mensaje está guardado y se ve al
recargar, pero no llega en vivo ni a la búsqueda. Cerrar ese hueco pide un
Transactional Outbox, fuera de alcance a propósito.

El hub vive en memoria: con varias instancias, cada una necesitaría su propio
consumer group para recibir todos los eventos.
