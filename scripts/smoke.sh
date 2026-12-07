#!/usr/bin/env bash
# Prueba de punta a punta contra el stack levantado. Uso: bash scripts/smoke.sh
# Necesita curl y Node 22+ (por el WebSocket).
set -euo pipefail
export BASE="${BASE:-http://localhost:3000}"
RUN=$(date +%s)

ok()   { echo "  ok  $1"; }
die()  { echo "FALLÓ: $1" >&2; exit 1; }
code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
post() { curl -s -X POST "$BASE$1" -d "$2"; }
field() { sed -E "s/.*\"$1\":\"([^\"]*)\".*/\1/"; }
wait_for() { # url patrón
  for _ in $(seq 30); do
    grep -qF -- "$2" <<<"$(curl -s "$BASE$1")" && return 0
    sleep 1
  done
  die "$1 nunca mostró $2: $(curl -s "$BASE$1")"
}

[[ $(code "$BASE/health") == 200 ]] || die health; ok health

ch=$(post /channels "{\"name\":\"smoke-$RUN\",\"created_by\":\"patricio\"}" | field id)
[[ $(code -X POST "$BASE/channels" -d "{\"name\":\"smoke-$RUN\",\"created_by\":\"x\"}") == 409 ]] || die duplicado
[[ $(code -X POST "$BASE/channels" -d '{"name":"Con Espacio","created_by":"x"}') == 400 ]] || die nombre
ok "canal creado, 409 repetido, 400 nombre inválido"

msg="$BASE/channels/$ch/messages"
[[ $(code -X POST "$msg" -d '{"user":"ana","text":"hola"}') == 403 ]] || die "esperaba 403"
[[ $(code -X POST "$msg" -d '{"user":"patricio","text":"  "}') == 400 ]] || die "texto vacío"
[[ $(code -X POST "$BASE/channels/$ch/members" -d '{"user":"ana"}') == 201 ]] || die unirse
[[ $(code -X POST "$BASE/channels/$ch/members" -d '{"user":"ana"}') == 201 ]] || die "unirse dos veces"
ok "403 sin ser miembro, 400 vacío, unirse es idempotente"

# Fan-out y presencia con WebSockets de verdad, a través de nginx.
CH="$ch" RUN="$RUN" node <<'JS'
const { BASE, CH, RUN } = process.env
const ws = BASE.replace(/^http/, 'ws')
const post = (path, body) => fetch(BASE + path, { method: 'POST', body: JSON.stringify(body) }).then((r) => r.json())
const online = () => fetch(BASE + '/api/presence').then((r) => r.json()).then((p) => p.online)
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
function open(channel, user) {
  const socket = new WebSocket(`${ws}/ws?channel_id=${channel}&user=${user}`)
  const events = []
  socket.onmessage = (e) => events.push(JSON.parse(e.data))
  return { socket, events }
}
async function until(what, cond, seconds = 20) {
  for (let i = 0; i < seconds * 10; i++) {
    if (await cond()) return console.log(`  ok  ${what}`)
    await sleep(100)
  }
  console.error(`FALLÓ: ${what}`)
  process.exit(1)
}
const other = await post('/channels', { name: `otro-${RUN}`, created_by: 'patricio' })
const ana = open(CH, `ana-${RUN}`)
const beto = open(other.id, `beto-${RUN}`)
await until('sockets suscriptos', () => ana.events.some((e) => e.type === 'ready') && beto.events.some((e) => e.type === 'ready'))
await until('presencia online', async () => (await online()).includes(`ana-${RUN}`))
await post(`/channels/${CH}/messages`, { user: 'patricio', text: `deploy ${RUN} al 100% listo` })
await until('el mensaje llega por WebSocket', () => ana.events.some((e) => e.type === 'message' && e.message.text.includes(RUN)), 40)
await sleep(500)
if (beto.events.some((e) => e.type === 'message')) { console.error('FALLÓ: fan-out a otro canal'); process.exit(1) }
console.log('  ok  otro canal no lo recibe')
beto.socket.close()
await until('al desconectar pasa a offline', async () => !(await online()).includes(`beto-${RUN}`))
await post('/simulate/cut', { user: `ana-${RUN}` })
await sleep(500)
await until('tras un corte sigue online', async () => (await online()).includes(`ana-${RUN}`))
await until('y el TTL la pasa a offline', async () => !(await online()).includes(`ana-${RUN}`), 40)
process.exit(0)
JS

wait_for "/api/search?q=DEPLOY%20$RUN" "deploy $RUN"; ok "búsqueda sin distinguir mayúsculas"
wait_for "/api/search?q=$RUN%20al%20100%25" "deploy $RUN"; ok "el % se busca literal"
[[ $(curl -s "$BASE/api/search?q=$RUN%25listo") == '[]' ]] || die "el % actuó como comodín"; ok "el % no es comodín"
wait_for "/api/stats?by-channel" "\"channel_id\":\"$ch\",\"count\":1"; ok "stats por canal"
echo "Todo en orden."
