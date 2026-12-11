#!/usr/bin/env bash
set -euo pipefail

: "${IMAGE_PREFIX:?set IMAGE_PREFIX to the Docker Hub namespace followed by a slash}"
: "${IMAGE_TAG:?set IMAGE_TAG to the published tag}"
issuer=$(< .auth/issuer)
: "${issuer:?run scripts/prepare-auth.mjs before deploying}"

namespace=${NAMESPACE:-test}
kube=(kubectl -n "$namespace")
workdir=$(mktemp -d)
trap 'rm -rf "$workdir"' EXIT
umask 077

# Generate credentials only on first deploy. PostgreSQL retains them with its PVC.
if [[ -z $("${kube[@]}" get secret postgres-credentials --ignore-not-found -o name) ]]; then
    for key in POSTGRES_PASSWORD RESERVATION_PASSWORD PAYMENT_PASSWORD LOYALTY_PASSWORD; do
        printf '%s=%s\n' "$key" "$(openssl rand -hex 32)"
    done > "$workdir/postgres.env"
    "${kube[@]}" create secret generic postgres-credentials --from-env-file="$workdir/postgres.env"
fi

for mapping in postgres-init=k8s/init-db.sh operation-redis-config=redis/redis.conf; do
    "${kube[@]}" create configmap "${mapping%=*}" --from-file="${mapping#*=}" --dry-run=client -o yaml |
        "${kube[@]}" apply -f -
done
"${kube[@]}" apply -f k8s/postgres.yaml -f k8s/operation-redis.yaml
for store in postgres operation-redis; do
    "${kube[@]}" rollout status "statefulset/$store" --timeout=5m
done

for service in reservation payment loyalty gateway; do
    config=services/$service/config.docker.yaml
    cp "$config" "$workdir/config.yaml"
    ISSUER="$issuer" yq -i '.http.auth.issuer = strenv(ISSUER)' "$workdir/config.yaml"
    keys=(.auth/jwks.json)
    ingress=false
    shutdown_grace=30
    case $service in
        reservation) port=8070; database=reservations ;;
        payment) port=8060; database=payments ;;
        loyalty) port=8050; database=loyalties ;;
        gateway) port=8080; ingress=true; shutdown_grace=40 ;;
    esac
    if [[ $service == gateway ]]; then
        keys+=(.auth/recovery-key.json)
    else
        keys+=(.auth/recovery-jwks.json)
        password=$("${kube[@]}" get secret postgres-credentials \
            -o "jsonpath={.data.${service^^}_PASSWORD}" | base64 --decode)
        URL="postgres://$service:$password@reservation-db:5432/$database?sslmode=disable" \
            yq -i '.database.url = strenv(URL)' "$workdir/config.yaml"
    fi
    # Restart the pod when the mounted config changes, even with the same image tag.
    config_checksum=$(cat "$workdir/config.yaml" "${keys[@]}" | sha256sum | cut -d " " -f 1)
    "${kube[@]}" create secret generic "$service-config" \
        --from-file="$workdir/config.yaml" --from-file="${keys[0]}" --from-file="${keys[1]}" \
        --dry-run=client -o yaml | "${kube[@]}" apply -f -
    helm upgrade --install "$service" helm/service --namespace "$namespace" \
        --set-string "image=${IMAGE_PREFIX}lab2-$service:$IMAGE_TAG" \
        --set-string "configSecret=$service-config" --set-string "configChecksum=$config_checksum" \
        --set "port=$port" --set "ingress.enabled=$ingress" --set "terminationGracePeriodSeconds=$shutdown_grace" \
        --set-string "ingress.className=${INGRESS_CLASS:-nginx}" --wait --timeout 5m
done
