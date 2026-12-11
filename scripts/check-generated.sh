#!/usr/bin/env bash
set -euo pipefail

snapshot=$(mktemp -d)
trap 'rm -rf "$snapshot"' EXIT
paths=(services/{reservation,payment,loyalty}/ent
    services/gateway/internal/{rest/bookings/api,clients/contracts}/generated.go)
mapfile -t mocks < <(find services -name '*_mock_test.go')
cp -a --parents "${paths[@]}" "${mocks[@]}" "$snapshot"
for service in reservation payment loyalty gateway; do
    make -C "services/$service" generate
done
mapfile -t generated < <(find services -name '*_mock_test.go')
for path in "${paths[@]}" "${mocks[@]}" "${generated[@]}"; do
    diff -ru "$snapshot/$path" "$path"
done
