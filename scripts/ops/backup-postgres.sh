#!/usr/bin/env bash
set -euo pipefail

# PlanetLogi Encrypted Daily PostgreSQL Backup Script (P5-INFRA-01)
# Requires: DATABASE_URL, BACKUP_ENCRYPTION_KEY, R2_BUCKET (optional)
TIMESTAMP="$(date -u +%Y%m%dT%H%M%SZ)"
OUT_DIR="${BACKUP_DIR:-/tmp/planetlogi-backups}"
mkdir -p "$OUT_DIR"

PLAIN_FILE="${OUT_DIR}/planetlogi-${TIMESTAMP}.sql.gz"
ENC_FILE="${PLAIN_FILE}.enc"

echo "[backup] Dumping PostgreSQL database..."
pg_dump "${DATABASE_URL:?DATABASE_URL is required}" --no-owner --no-acl | gzip -9 > "$PLAIN_FILE"

echo "[backup] Encrypting backup with AES-256-CBC + PBKDF2..."
openssl enc -aes-256-cbc -salt -pbkdf2 -iter 100000 \
  -in "$PLAIN_FILE" \
  -out "$ENC_FILE" \
  -pass env:BACKUP_ENCRYPTION_KEY

rm -f "$PLAIN_FILE"
sha256sum "$ENC_FILE" > "${ENC_FILE}.sha256"
echo "[backup] Encrypted archive ready: ${ENC_FILE}"
