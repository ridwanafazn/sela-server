#!/usr/bin/env bash
# Runs once, when the data volume is first created. The application owns its
# database but is not a superuser, so the extensions are made here.
set -euo pipefail

psql -v ON_ERROR_STOP=1 -U postgres -v pass="$SELA_DB_PASSWORD" <<'SQL'
CREATE ROLE sela_owner LOGIN PASSWORD :'pass';
CREATE DATABASE sela OWNER sela_owner;
\connect sela
CREATE EXTENSION citext;
CREATE EXTENSION vector;
SQL
