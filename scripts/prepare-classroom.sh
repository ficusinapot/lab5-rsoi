#!/usr/bin/env bash
set -euo pipefail

if [[ $# -gt 0 ]]; then
    psql_command=(kubectl -n "$1" exec -i postgres-0 -- psql -U postgres)
else
    psql_command=(docker compose exec -T reservation-db psql -U program)
fi

"${psql_command[@]}" -X -v ON_ERROR_STOP=1 -d reservations <<'SQL'
INSERT INTO hotels (hotel_uid, name, country, city, address, stars, price)
VALUES ('049161bb-badd-4fa8-9d90-87c9a82b0668', 'Ararat Park Hyatt Moscow',
        'Россия', 'Москва', 'Неглинная ул., 4', 5, 10000)
ON CONFLICT (hotel_uid) DO NOTHING;
SQL
"${psql_command[@]}" -X -v ON_ERROR_STOP=1 -d loyalties <<'SQL'
INSERT INTO loyalty (username, reservation_count, status, discount)
VALUES ('Test Max', 25, 'GOLD', 10) ON CONFLICT (username) DO NOTHING;
SQL
