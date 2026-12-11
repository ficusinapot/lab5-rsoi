#!/usr/bin/env bash
set -euo pipefail

docker compose up -d keycloak
curl -fsS --retry 30 --retry-all-errors --retry-delay 2 --retry-max-time 120 --max-time 5 \
    http://127.0.0.1:8081/realms/lab5/.well-known/openid-configuration >/dev/null
IDENTITY_PROVIDER_URL=http://127.0.0.1:8081/realms/lab5 node scripts/prepare-auth.mjs
docker compose up -d --wait --wait-timeout 120 "$@"
scripts/prepare-classroom.sh
