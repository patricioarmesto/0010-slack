# ADR-001: WebSocket para tiempo real

Estado: aceptado.

## Contexto

Un mensaje tiene que aparecer en las pantallas abiertas sin que nadie recargue.
Con polling, cada pestaña consulta cada pocos segundos: la mayoría de las
respuestas vienen vacías y el mensaje igual llega con demora.

## Decisión

Cada pestaña abre un WebSocket por el canal que está mirando. El servidor empuja
los mensajes de ese canal. Escribir sigue siendo un `POST`: tiene códigos de
respuesta claros (400, 403) y el socket queda de una sola dirección.

## Consecuencias

El servidor mantiene conexiones abiertas y su registro en memoria, así que hay
una sola instancia. El navegador tiene que reconectar solo y, al hacerlo, pedir
el historial para completar lo que se perdió. Descarta repetidos por id.

Server-Sent Events alcanzaría para empujar mensajes; WebSocket suma ping/pong,
que usamos como heartbeat de presencia.
