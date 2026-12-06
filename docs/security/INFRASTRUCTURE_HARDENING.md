# Trezutil — Infrastructure hardening (batch 5, first inspection)

Read-only inspection of the production VPS as `trezutil-deploy` (no root), 2026-12-06. Nothing was changed. Root-only facts (firewall rules, nginx files, PostgreSQL roles) are **not yet known**.

## Observed
| Item | Observation | Risk |
|---|---|---|
| Public listeners | 22, 80, 443 and also 21 (FTP), 25/465/587 (mail), 110/143/993/995 (mail), 2222, 10000 and 20000 (look like hosting-panel ports) | The box runs a hosting panel and a mail stack besides Trezutil and Odoo: a large attack surface that Trezutil does not control. Confirm each is wanted; close the rest at the firewall. |
| Internal-only | Trezutil gateway 127.0.0.1:18080, PostgreSQL 5432, MySQL 3306, Odoo 8069/8072 on 127.0.0.1; Trezutil services have no host port | Good: the application services are not reachable from outside. |
| SSH | `PasswordAuthentication no` (good); **`PermitRootLogin yes`** | P1: root can log in with a key; prefer `prohibit-password` or `no` once a non-root sudo user is verified. Do not change without a second working session open. |
| Firewall | `ufw` not installed; iptables/nftables not readable without root | Unknown. Needs a root read (`nft list ruleset`, `iptables -S`). |
| Intrusion protection | fail2ban, nginx and ufw services report active | fail2ban jails not read (needs root): confirm an sshd jail exists. |
| Leftover container | `trezutil-itest` (a PostgreSQL) on 127.0.0.1:55432 | Local only, but a test database does not belong on the production host: confirm and remove with the owner's approval. |
| Backups | Dumps with `.sha256` files exist (latest 2026-12-06); taken by `deploy.sh` | **Restore never proven**; no off-host copy seen; no encryption seen. |
| Disk | 62 GB free | Fine. |

## Proposals (each needs your approval; none applied)
1. Root session, read-only first: firewall ruleset, `nginx -T` (headers, limits, TLS), `fail2ban-client status`, PostgreSQL roles, cron entries.
2. Firewall: allow 22/80/443 (+ mail ports only if the mail stack is used); everything else closed; verify from a second connection before saving.
3. SSH: `PermitRootLogin prohibit-password` after confirming key access for a sudo user.
4. PostgreSQL: split migration and application roles (SEC-004), tested on a copy first.
5. Backups: encrypt, copy off the host, and prove a restore on an isolated machine (`trezutil-itest` is not that).
6. Cloudflare: proxy + WAF + rate rules; exempt `/api/v1/webhooks/*` first (WhatsApp, Stripe, SasPay).
7. Apply `deployments/nginx/trezutil.conf` (gzip block, still pending).
