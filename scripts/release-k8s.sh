#!/usr/bin/env bash
set -euo pipefail

: "${KUBE_CONFIG:?configure KUBE_CONFIG}"
: "${GATEWAY_RECOVERY_KEY:?configure GATEWAY_RECOVERY_KEY}"
export NAMESPACE=lab5
export IDENTITY_PROVIDER_URL=http://127.0.0.1:18081/realms/lab5
export GATEWAY_URL=http://127.0.0.1:18080

scratch=$(mktemp -d)
export KUBECONFIG="$scratch/kubeconfig"
umask 077
printf '%s\n' "$KUBE_CONFIG" > "$KUBECONFIG"
trap 'kill ${keycloak_forward:-} ${gateway_forward:-} 2>/dev/null || true; rm -rf "$scratch"' EXIT

kube=(kubectl -n "$NAMESPACE")
"${kube[@]}" port-forward svc/keycloak 18081:8080 > "$scratch/keycloak.log" 2>&1 &
keycloak_forward=$!
curl -fsS --retry 20 --retry-all-errors --retry-delay 1 --max-time 5 \
    "$IDENTITY_PROVIDER_URL/.well-known/openid-configuration" >/dev/null
node scripts/prepare-auth.mjs
scripts/deploy-k8s.sh
scripts/prepare-classroom.sh "$NAMESPACE"

export OAUTH_USERNAME=lab5-test OAUTH_CLIENT_ID=lab5-postman
for field in OAUTH_CLIENT_SECRET OAUTH_PASSWORD; do
    value=$("${kube[@]}" get secret keycloak-credentials -o "jsonpath={.data.$field}" | base64 --decode)
    if [[ ${GITHUB_ACTIONS:-} == true ]]; then
        printf '::add-mask::%s\n' "$value"
    fi
    export "$field=$value"
done
"${kube[@]}" port-forward svc/gateway 18080:8080 > "$scratch/gateway.log" 2>&1 &
gateway_forward=$!
curl -fsS --retry 20 --retry-all-errors --retry-delay 1 --max-time 5 "$GATEWAY_URL/manage/health" >/dev/null
node scripts/check-oidc.mjs
node scripts/prepare-postman.mjs > "$scratch/postman.json"
newman run -e "$scratch/postman.json" v2/postman/collection.json
