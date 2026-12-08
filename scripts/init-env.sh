#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
if [ -e .env ]; then
  echo '.env already exists; leaving it unchanged.'
  exit 0
fi
umask 077
command -v openssl >/dev/null || { echo 'openssl is required to generate secrets'; exit 1; }
{
  echo 'APP_IMAGE=stevensign/family-ledger:1.2.0'
  echo 'APP_PORT=18080'
  printf 'JWT_SECRET=%s\n' "$(openssl rand -hex 32)"
  printf 'MYSQL_ROOT_PASSWORD=%s\n' "$(openssl rand -hex 24)"
  printf 'MYSQL_PASSWORD=%s\n' "$(openssl rand -hex 24)"
  echo 'ACCESS_TOKEN_HOURS=24'
  echo 'REFRESH_TOKEN_DAYS=30'
  echo 'COOKIE_SECURE=false'
} > .env
echo 'Generated .env with unique secrets. Run: docker compose up -d'
