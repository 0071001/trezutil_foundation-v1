#!/usr/bin/env sh
# Encrypt the newest daily backup for a copy kept OFF this host, and (optionally) send it.
#
# A dump on the same disk as the database protects against a mistake, not against losing the machine. This script
# makes the copy that can safely leave: it is encrypted with a PUBLIC key, so the server never holds the means to read
# it back (keep the private key offline, with the owner and one trusted person).
#
# Usage (after the owner chose where copies go; nothing here runs on its own):
#   GPG_RECIPIENT=<key id or e-mail of the public key already imported with: gpg --import owner.pub> \
#   OFFSITE_COMMAND='rclone copy "$FILE" remote:trezutil-backups/' \
#   scripts/ops/backup-encrypt.sh
# OFFSITE_COMMAND is optional; it gets the encrypted file path in $FILE. Without it the encrypted copy is only
# written to ENCRYPTED_DIR for you to fetch.
#
# Restore later, on a machine that holds the private key:
#   gpg --decrypt trezutil-YYYYMMDDTHHMMSSZ.dump.gpg > trezutil.dump && scripts/ops/restore-check.sh trezutil.dump
set -eu
umask 077
SRC_DIR="${BACKUP_DIR:-$HOME/backups/daily}"
OUT_DIR="${ENCRYPTED_DIR:-$HOME/backups/encrypted}"
: "${GPG_RECIPIENT:?set GPG_RECIPIENT to the public key to encrypt for}"
command -v gpg >/dev/null || { echo "gpg is not installed" >&2; exit 2; }

latest="$(ls -t "$SRC_DIR"/trezutil-*.dump 2>/dev/null | head -1)"
[ -n "$latest" ] || { echo "no backup found in $SRC_DIR" >&2; exit 2; }
if [ -f "$latest.sha256" ]; then ( cd "$SRC_DIR" && sha256sum -c "$(basename "$latest").sha256" >/dev/null ) || { echo "checksum mismatch on $latest" >&2; exit 3; }; fi

mkdir -p "$OUT_DIR"
FILE="$OUT_DIR/$(basename "$latest").gpg"
gpg --batch --yes --trust-model always --recipient "$GPG_RECIPIENT" --output "$FILE" --encrypt "$latest"
# It must be an encrypted packet addressed to that key (this does not need the private key).
gpg --batch --list-packets "$FILE" 2>/dev/null | grep -q "pubkey enc packet" || { echo "the encrypted file looks wrong" >&2; rm -f "$FILE"; exit 4; }
( cd "$OUT_DIR" && sha256sum "$(basename "$FILE")" > "$(basename "$FILE").sha256" )
echo "encrypted copy: $FILE"

if [ -n "${OFFSITE_COMMAND:-}" ]; then
  export FILE
  sh -c "$OFFSITE_COMMAND" && echo "sent off-host"
fi
# keep the last 14 encrypted copies locally
ls -t "$OUT_DIR"/*.gpg 2>/dev/null | tail -n +15 | while read -r old; do rm -f "$old" "$old.sha256"; done
