#!/usr/bin/env bash
set -u
cd "$(dirname "$0")/.."

log() { echo "$(date '+%F %T') $*"; }

until docker info >/dev/null 2>&1; do
  log "waiting for Docker to be ready..."
  sleep 5
done
log "Docker is up"

while true; do
  if ! curl -fsS -m 5 "http://127.0.0.1:8080/healthz" >/dev/null 2>&1; then
    log "api not healthy or unreachable, running docker compose up -d"
    docker compose --env-file .env.prod up -d
  fi
  sleep 30
done