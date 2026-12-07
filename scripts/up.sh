#!/usr/bin/env bash
# Libera el puerto y levanta la app. Uso: bash scripts/up.sh [-d]
set -euo pipefail
cd "$(dirname "$0")/.."
PORT="${FRONTEND_PORT:-3000}"

# Si el puerto lo publica un contenedor, se frena el contenedor (no se borra:
# vuelve con `docker start <nombre>`).
docker ps --filter "publish=$PORT" --format '{{.ID}} {{.Names}}' | while read -r id name; do
  echo "Freno el contenedor '$name', que usa el puerto $PORT."
  docker stop "$id" >/dev/null
done

# Si es un proceso común, se lo termina. Nunca el de Docker: es el que escucha en
# nombre de todos los contenedores, y matarlo apagaría Docker entero.
for pid in $(lsof -nP -tiTCP:"$PORT" -sTCP:LISTEN || true); do
  cmd=$(ps -p "$pid" -o comm= || true)
  case "$(tr '[:upper:]' '[:lower:]' <<<"$cmd")" in
    '' | *docker* | *orbstack* | *vpnkit* | *limactl*) ;;
    *)
      echo "Termino el proceso $pid ($cmd), que usa el puerto $PORT."
      kill "$pid"
      ;;
  esac
done

exec docker compose up --build "$@"
