# 0010-slack — ¿Cómo funciona Slack?

Curso de nivel medio · 9 mar 2027 · repo `patricioarmesto/0010-slack`.

## Qué se construye

Un mini Slack didáctico en localhost: canales, mensajes en vivo por WebSocket,
presencia online / offline y búsqueda. Muestra cómo un mensaje se guarda, se
anuncia y llega solo a quienes tienen abierto el canal. El código está comentado
en español rioplatense, explicando el porqué de cada decisión.

## Cómo correrlo

```bash
docker compose up
```

Abrir http://localhost:3000. No hace falta configurar nada: `.env` trae los
valores de prueba.

- Si el puerto 3000 está ocupado: `bash scripts/up.sh` frena lo que lo esté
  usando y levanta la app. También podés usar otro: `FRONTEND_PORT=3010 docker compose up`.
- Después de cambiar código: `docker compose up --build`.
- Para borrar todos los datos: `docker compose down -v`.

## Arquitectura en texto

```
Navegador ── :3000 ──> nginx (frontend React)
                          │  HTTP y WebSocket
                          v
                    backend (Go, :8080)
  POST /channels/:id/messages ──> membresía ──> Postgres ──> Kafka: messages.events
                                                              │                 │
                                                    grupo "fanout"     grupo "reporter"
                                                              │          batch insert
                                                              v                 v
  GET /ws  <── mensajes del canal ──────────────────────── hub          ClickHouse
    │                                                                     │
    └── presence:{user} en Redis (TTL 30s)             GET /api/search, /api/stats
```

| Pieza | Código | Rol |
|---|---|---|
| API | `internal/api` | Canales, miembros y mensajes; valida y publica |
| Tiempo real | `internal/realtime` | WebSocket, fan-out y presencia |
| Reportes | `internal/report` | Consumer, batch insert, búsqueda y stats |
| Eventos | `internal/events` | Publicar y consumir `messages.events` |
| Postgres | `internal/store` | Fuente de verdad |
| Frontend | `frontend/src` | React, Tailwind y Recharts |

El backend es un solo binario; API, WebSocket y los dos consumidores corren como
goroutines. El vocabulario está en [GLOSSARY.md](GLOSSARY.md).

### Endpoints

| Método y ruta | Respuestas |
|---|---|
| `POST /channels` `{name, created_by}` | 201, 400, 409 si el nombre existe |
| `GET /channels` | Todos, por nombre |
| `POST /channels/:id/members` `{user}` | 201 (también si ya era miembro), 400, 404 |
| `GET /channels/:id/members` | Nombres |
| `POST /channels/:id/messages` `{user, text}` | 201, 400, 403 si no es miembro, 404 |
| `GET /channels/:id/messages` | Últimos 50 |
| `GET /ws?channel_id=…&user=…` | WebSocket: `ready`, `message`, `presence` |
| `GET /api/presence` | `{"online": [...]}` |
| `GET /api/search?q=…` | Hasta 20, del más nuevo al más viejo |
| `GET /api/stats?by-channel` | Mensajes por canal |
| `POST /simulate/cut` `{user}` | Corta sus conexiones sin borrar la presencia |
| `GET /health` | 200 |

## Alcance y decisiones de diseño

- Mensajes en vivo por WebSocket, no por polling
  ([ADR-001](docs/adr/ADR-001-websocket-tiempo-real.md)).
- Presencia en Redis con TTL de 30s y heartbeat de 10s
  ([ADR-002](docs/adr/ADR-002-presencia-redis-ttl.md)).
- El mensaje se guarda en Postgres y después se anuncia en Kafka
  ([ADR-003](docs/adr/ADR-003-fan-out-con-kafka.md)).
- ClickHouse solo para búsqueda y reportes
  ([ADR-004](docs/adr/ADR-004-busqueda-clickhouse.md)).
- Los canales son públicos: cualquiera lee, solo los miembros escriben. Quien
  crea un canal queda como miembro.
- No hay login: el nombre se elige por pestaña y el servidor le cree.
- La búsqueda no distingue mayúsculas (`ILIKE`), toma `%` y `_` como texto y
  descarta repetidos por `message_id`.
- Canales, miembros, presencia y stats se refrescan cada 5s; los mensajes, no.
- Solo el puerto 3000 se publica, y solo en `127.0.0.1`: sin autenticación, la
  app no debe quedar expuesta en la red.

## Qué queda fuera a propósito

Threads, reacciones con emoji, video, llamadas, autenticación, canales privados,
Transactional Outbox, DLT, Exactly-Once, Schema Registry, manejo fino de
rebalancing, monitoreo de producción y más de una instancia del backend. Están
**fuera de alcance a propósito**: el objetivo es entender el recorrido de un
mensaje y de la presencia.

## Cómo probar

1. Abrí http://localhost:3000 en dos pestañas, con nombres distintos.
2. En la primera creá `general`. En la segunda intentá escribir: la API responde
   403. Apretá **Unirme** y enviá: aparece en la otra pestaña sin refrescar.
3. Cerrá una pestaña: la persona pasa a offline en la lista de miembros.
4. En una pestaña apretá **Simular corte**: sigue online en la otra hasta que
   vence el TTL (unos 30s). Mientras tanto, enviá mensajes desde la otra y
   apretá **Reconectar**: aparecen todos.
5. Buscá `deploy` después de escribir un mensaje con esa palabra.
6. De punta a punta, con el stack levantado: `bash scripts/smoke.sh` (Node 22+).
7. Tests: `go test ./...` y `cd frontend && npm ci && npm run build`.
