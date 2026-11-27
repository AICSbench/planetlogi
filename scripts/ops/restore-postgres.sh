#!/usr/bin/env bash
set -euo pipefail

# PlanetLogi Disaster Recovery PostgreSQL Restore Script (P5-INFRA-01)
# Usage: BACKUP_ENCRYPTION_KEY=... TARGET_DATABASE_URL=... ./restore-postgres.sh <backup.sql.gz.enc>
ENC_FILE="${1:?Provide path to encrypted .sql.gz.enc backup file}"

if [ -f "${ENC_FILE}.sha256" ]; then
  echo "[restore] Verifying SHA-256 checksum..."
  sha256sum -c "${ENC_FILE}.sha256"
fi

echo "[restore] Decrypting and restoring into TARGET_DATABASE_URL..."
openssl enc -d -aes-256-cbc -pbkdf2 -iter 100000 \
  -in "$ENC_FILE" \
  -pass env:BACKUP_ENCRYPTION_KEY \
  | gunzip -c \
  | psql "${TARGET_DATABASE_URL:?TARGET_DATABASE_URL is required}" -v ON_ERROR_STOP=1

echo "[restore] Disaster recovery restore succeeded cleanly!"
