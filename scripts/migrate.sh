#!/bin/sh
set -eu

action=$1
config=$2
migration_config=$3
atlas=${ATLAS:-atlas}
yq=${YQ:-yq}
directory=$("$yq" -er '.directory' "$migration_config")

case "$action" in
    hash|validate)
        exec "$atlas" migrate "$action" --dir "file://$directory"
        ;;
esac

dsn=$("$yq" -er '.database.url' "$config")
duration=$("$yq" -er '.timeout' "$migration_config")
set -- "$action" --dir "file://$directory" --url "$dsn"
if [ "$action" = apply ]; then
    lock=$("$yq" -er '.lock_timeout' "$migration_config")
    set -- "$@" --lock-timeout "$lock"
fi
exec timeout "$duration" "$atlas" migrate "$@"
