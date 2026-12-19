#!/usr/bin/env bash
# Deploy přes Docker Hub: lokálně postaví image (linux/amd64), pushne ji do
# registry, na serveru ji stáhne a restartuje stack.
#
# Použití:   DOCKER_REPO=uzivatel/happytime-backend deploy/deploy.sh user@server [tag]
# Proměnné:  DOCKER_REPO (povinné), REMOTE_DIR (výchozí ~/happytime),
#            PLATFORM (výchozí linux/amd64)
#
# Předpoklady: lokálně `docker login`; na serveru `docker login`, pokud je
# repozitář privátní. Tag je výchozí krátký git hash (+ -dirty při změnách).
set -euo pipefail

SERVER="${1:?Použití: DOCKER_REPO=uzivatel/repo $0 user@server [tag]}"
DOCKER_REPO="${DOCKER_REPO:?Nastavte DOCKER_REPO, např. uzivatel/happytime-backend}"
REMOTE_DIR="${REMOTE_DIR:-happytime}"
PLATFORM="${PLATFORM:-linux/amd64}"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TAG="${2:-$(git -C "$ROOT" rev-parse --short HEAD)$(git -C "$ROOT" diff --quiet HEAD -- || echo -dirty)}"
IMAGE="${DOCKER_REPO}:${TAG}"

echo "==> Kontrola serveru ${SERVER}:${REMOTE_DIR}"
ssh "$SERVER" "mkdir -p '$REMOTE_DIR'"
if ! ssh "$SERVER" "test -f '$REMOTE_DIR/.env'"; then
  echo "CHYBA: na serveru chybí ${REMOTE_DIR}/.env." >&2
  echo "Vytvořte ho (vzor: deploy/.env.example) s DOMAIN a PUBLIC_URL a spusťte znovu:" >&2
  echo "  scp ${ROOT}/deploy/.env.example ${SERVER}:${REMOTE_DIR}/.env" >&2
  exit 1
fi

echo "==> Build + push ${IMAGE} (${PLATFORM})"
docker buildx build --platform "$PLATFORM" -t "$IMAGE" --push "$ROOT/backend"

echo "==> Nahrávám compose soubory"
scp -q "$ROOT/deploy/docker-compose.yml" "$ROOT/deploy/Caddyfile" "${SERVER}:${REMOTE_DIR}/"

echo "==> Nasazuji na serveru"
ssh "$SERVER" bash -s -- "$REMOTE_DIR" "$IMAGE" <<'REMOTE'
set -euo pipefail
cd "$1"
IMAGE="$2"
if grep -q '^BACKEND_IMAGE=' .env; then
  prev="$(grep '^BACKEND_IMAGE=' .env | cut -d= -f2-)"
  sed -i "s|^BACKEND_IMAGE=.*|BACKEND_IMAGE=${IMAGE}|" .env
else
  prev=""
  echo "BACKEND_IMAGE=${IMAGE}" >> .env
fi
echo "$prev" > .previous_image
docker compose pull backend
docker compose up -d --remove-orphans

echo "==> Čekám na healthy backend"
for i in $(seq 1 30); do
  status="$(docker inspect -f '{{.State.Health.Status}}' "$(docker compose ps -q backend)" 2>/dev/null || echo starting)"
  [ "$status" = "healthy" ] && { echo "backend: healthy"; docker compose ps; exit 0; }
  sleep 2
done
echo "CHYBA: backend se do 60 s nestal healthy. Logy:" >&2
docker compose logs --tail=50 backend >&2
echo "Rollback: nastavte BACKEND_IMAGE=${prev:-<předchozí>} v .env a spusťte docker compose up -d" >&2
exit 1
REMOTE

echo "==> Hotovo: ${IMAGE}"
