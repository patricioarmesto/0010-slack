# ADR-002: Presencia en Redis con TTL

Estado: aceptado.

## Contexto

La presencia cambia todo el tiempo, caduca sola y nadie necesita su historia. Un
navegador que pierde la red no avisa que se fue.

## Decisión

`SET presence:{user} online EX 30` al conectar, renovado cada 10s solo si el
navegador contesta el ping. Al cerrarse la última conexión de la persona se borra
la clave y se avisa al canal.

## Consecuencias

Una salida prolija se ve al instante; un corte, en hasta 30s, porque nadie avisa
cuando vence una clave y por eso la lista se vuelve a consultar. Si Redis se
reinicia, la presencia se reconstruye con el siguiente heartbeat.

En Postgres habría una escritura cada 10s por persona y haría falta un proceso
que limpie a quienes quedaron "online" para siempre.
