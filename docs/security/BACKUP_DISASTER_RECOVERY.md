# Trezutil — Backups and disaster recovery (batch 7)

## What is in place (checked on the production host, 2026-12-06)
| Item | State |
|---|---|
| Daily PostgreSQL dump | Cron 02:30 (`~/bin/trezutil-backup.sh` → `scripts/ops/backup.sh`): custom-format dump, read back with `pg_restore --list`, SHA-256 written, 14 days kept in `~/backups/daily`. The log shows consecutive successes. |
| Dump at every deployment | `deploy.sh` backs up before migrating (`~/trezutil/backups`). |
| **Restore proof** | **Done 2026-12-06**: the 18:07 dump restored with `scripts/ops/restore-check.sh` into a scratch database on the server; users, organizations, listings, orders, reservations, conversations matched the live database, the exclusion constraints were present, the scratch database was dropped. Repeat monthly and after any migration that changes data. |
| What is not backed up | OpenSearch (a projection rebuilt from PostgreSQL by the search service), the images and web app (rebuilt from git), `app.env` (**secrets**, see below). |
| Off-host copy | **None.** Dumps live on the same disk as the database. |
| Encryption | **None** at rest on the host. |

## Gaps and the fix prepared (not switched on)
1. **Off-host, encrypted copy.** `scripts/ops/backup-encrypt.sh` encrypts the newest daily dump with a **public** key (the server cannot decrypt it) and optionally hands it to a command of your choice (`rclone`, `scp`…). It needs from the owner: a GPG key pair (private key kept offline), and a destination (object storage account or another machine). Add it to the cron after `trezutil-backup.sh`.
2. **`app.env`** holds every secret and is not in any backup: keep an encrypted copy of it with the owner (password manager), refreshed after each rotation.
3. **Point-in-time recovery** (WAL archiving) is not set up: a crash at 23:00 loses everything since 02:30.

## Objectives
| | Today | Target after the gaps above |
|---|---|---|
| RPO (data you can lose) | up to 24 h (daily dump), on the same disk | 24 h off-host now; ~minutes with WAL archiving |
| RTO (time to be back) | about 1–2 h: new host or repaired disk, Docker, `git clone`, `app.env`, `deploy.sh`, restore the dump | about 1 h with the runbook below rehearsed |

## Recovery runbook (host lost or database corrupted)
1. Get the latest dump (host disk, else the off-host encrypted copy; decrypt with the offline private key) and `app.env`.
2. New or repaired host: Docker + compose, `git clone`, put `app.env` in `deployments/docker/`, `git checkout` the deployed commit (`git log` on the old host, or the deployment record).
3. Start PostgreSQL only: `docker compose -p trezutil -f deployments/docker/docker-compose.app.yml -f deployments/docker/docker-compose.vps.yml --env-file deployments/docker/app.env up -d postgres`.
4. Restore: `docker exec -i trezutil-postgres-1 pg_restore -U trezutil -d trezutil --clean --if-exists --no-owner < trezutil.dump` (**only on an empty or replaced database**; never on a live one without a fresh backup first).
5. `bash scripts/ops/deploy.sh` (migrations are idempotent, forward-only), then `scripts/ops/check-seo.sh https://trezutil.com`, `/readyz`, and a real sign-in.
6. Search results refill by themselves once the search service re-indexes; check a search.
7. Point DNS/nginx at the new host if it changed; re-register webhook URLs only if the public address changed.
8. Record: what failed, the data loss window (last dump time), and what to change.

## Rehearsal calendar
Monthly: `scripts/ops/restore-check.sh <latest daily dump>` on the host. Quarterly: a full rebuild on a spare machine from the off-host copy (not possible until the off-host copy exists).
