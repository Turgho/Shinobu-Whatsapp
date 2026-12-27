#!/usr/bin/env bash
# START do dashboard da Square Cloud: sobe o servidor PO Token
# (bgutil-ytdlp-pot-provider) em background e executa o bot em foreground.
#
# Uso no dashboard:  bash scripts/start.sh
#
# - Loop de auto-restart: se o servidor morrer, ele volta em 5s.
# - Healthcheck na porta 4416 antes de partir pro bot; se não subir em 30s,
#   o bot segue assim mesmo (o resto do Shinobu funciona; !play fica 403)
#   e o motivo fica no log abaixo.
# - `exec ./Shinobu` no final: os sinais do container (SIGTERM) chegam
#   direto ao bot, sem shell intermediário.
set -u

cd "$(dirname "$0")/.." || exit 1
ROOT="$(pwd)"

POT_PORT=4416
POT_DIR="bin/bgutil-pot-server"
POT_LOG="storage/bgutil-pot-server.log"
DENO="./bin/deno"
BOT="./Shinobu"

if [ ! -x "$BOT" ]; then
    echo "[start.sh] $BOT ausente ou sem permissão de execução. Confira o build e o deploy." >&2
    exit 1
fi

mkdir -p storage || exit 1
: > "$POT_LOG" || exit 1

# Servidor já vivo (ex.: processo órfão de um boot anterior)? Não duplica.
port_open() {
    (exec 3<>"/dev/tcp/127.0.0.1/${POT_PORT}") 2>/dev/null
}

attempted=0
if port_open; then
    echo "[start.sh] pot-server já em 127.0.0.1:${POT_PORT}"
    attempted=1
else
    missing=""
    [ -x "$DENO" ] || missing="$DENO (execute scripts/setup.sh)"
    [ -f "$POT_DIR/src/main.ts" ] || missing="${missing:+$missing | }$POT_DIR/src/main.ts (pasta do servidor fora do ZIP)"
    [ -d "$POT_DIR/node_modules" ] || missing="${missing:+$missing | }$POT_DIR/node_modules (rode npm ci no setup)"
    if [ -n "$missing" ]; then
        echo "[start.sh] pot-server INDISPONÍVEL — ausente: $missing"
        echo "[start.sh] !play segue com HTTP 403 até isso ser corrigido"
    else
        # Subshell em background com loop de auto-restart.
        (
            while true; do
                (cd "$ROOT/$POT_DIR" && DENO_NO_UPDATE_CHECK=1 "$ROOT/$DENO" run \
                    --allow-env --allow-net --allow-ffi=node_modules \
                    --allow-read=node_modules src/main.ts --port "$POT_PORT") \
                    >>"$ROOT/$POT_LOG" 2>&1
                echo "[start.sh] pot-server caiu ($(date -Iseconds)); reiniciando em 5s" \
                    | tee -a "$ROOT/$POT_LOG"
                sleep 5
            done
        ) &
        echo "[start.sh] pot-server iniciando em 127.0.0.1:${POT_PORT} (log: $POT_LOG)"
        attempted=1
    fi
fi

# Healthcheck: espera a porta responder (máx. 30s).
if [ "$attempted" = 1 ]; then
    ready=0
    for _ in $(seq 1 30); do
        if port_open; then
            ready=1
            break
        fi
        sleep 1
    done
    if [ "$ready" != 1 ]; then
        echo "[start.sh] AVISO: pot-server não respondeu em ${POT_PORT} — bot segue sem PO Token"
        echo "[start.sh] ---- últimas linhas de $POT_LOG ----"
        tail -n 20 "$POT_LOG" 2>/dev/null
    fi
fi

# Bot em foreground: sinais do container vão direto a ele.
exec "$BOT"
