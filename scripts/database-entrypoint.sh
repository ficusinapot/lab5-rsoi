#!/bin/sh
set -eu

config=/app/config.yaml
case "${1:-}" in
    --config) config=$2 ;;
    --config=*) config=${1#--config=} ;;
esac
migrate apply "$config" /app/migrations.yaml
exec app "$@"
