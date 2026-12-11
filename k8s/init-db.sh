#!/usr/bin/env bash
set -euo pipefail

psql --username postgres --dbname postgres --set ON_ERROR_STOP=1 \
    --set reservation_password="$RESERVATION_PASSWORD" \
    --set payment_password="$PAYMENT_PASSWORD" \
    --set loyalty_password="$LOYALTY_PASSWORD" <<'SQL'
CREATE ROLE reservation LOGIN PASSWORD :'reservation_password';
CREATE ROLE payment LOGIN PASSWORD :'payment_password';
CREATE ROLE loyalty LOGIN PASSWORD :'loyalty_password';

CREATE DATABASE reservations OWNER reservation;
CREATE DATABASE payments OWNER payment;
CREATE DATABASE loyalties OWNER loyalty;

REVOKE CONNECT ON DATABASE reservations FROM PUBLIC;
REVOKE CONNECT ON DATABASE payments FROM PUBLIC;
REVOKE CONNECT ON DATABASE loyalties FROM PUBLIC;
SQL
