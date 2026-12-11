#!/usr/bin/env bash
set -euo pipefail

postman=v2/lab4/postman
: "${AUTH_TOKEN:?set AUTH_TOKEN to a Keycloak access token}"
export AUTH_TOKEN
scratch=$(mktemp -d)
environment="$scratch/environment.json"
collection="$scratch/collection.json"
set_loyalty() {
    if [[ -n ${NAMESPACE:-} ]]; then
        kubectl -n "$NAMESPACE" scale deployment/loyalty --replicas="$1"
        kubectl -n "$NAMESPACE" rollout status deployment/loyalty --timeout=120s
    elif (( $1 )); then
        docker compose up -d --no-deps --no-recreate --wait --wait-timeout 120 loyalty
    else
        docker compose stop loyalty
    fi
}
trap 'if (( $? != 0 )); then set_loyalty 1 >/dev/null || true; fi; rm -rf "$scratch"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
jq --arg url "${GATEWAY_URL:-}" '
    if $url == "" then . else (.values[] | select(.key == "baseUrl")).value = ($url | rtrimstr("/")) end
    | .values += [{key: "accessToken", value: env.AUTH_TOKEN, enabled: true}]
' "$postman/environment.json" > "$environment"

jq '
    walk(if type == "object" and (.request | type == "object") then
        .request.header |= (map(select((.key | ascii_downcase) != "x-user-name"))
            + [{key: "Authorization", value: "Bearer {{accessToken}}", type: "text"}])
    else . end)
' "$postman/collection.json" > "$collection"

run_folder() {
    newman run --delay-request=100 --folder "$1" -e "$environment" \
        --export-environment "$environment" "$collection"
}

run_folder success
for step in 1 2 3 4; do
    set_loyalty "$((step % 2 == 0))"
    if (( step == 4 )); then
        read_value() { jq -er --arg key "$1" '.values[] | select(.key == $key).value' "$environment"; }
        url=$(read_value baseUrl)
        expected=$(read_value reservationCount)
        deadline=$((SECONDS + 30))
        until printf 'Authorization: Bearer %s\n' "$AUTH_TOKEN" |
            curl -fsS --max-time 2 -H @- "$url/api/v1/loyalty" 2>/dev/null |
            jq -e --argjson count "$expected" '.reservationCount == $count' >/dev/null; do
            if (( SECONDS >= deadline )); then
                echo "Loyalty counter did not converge within 30 seconds" >&2
                exit 1
            fi
            sleep 1
        done
    fi
    run_folder "step$step"
done
