# Déploiement : reversements, alertes vendeurs, inscription WhatsApp et demandes de pro forma

Branche `feature/procurement`. La production tourne sur `3b7901e` : cette branche apporte d'un coup tout ce qui a été fait depuis, dont ce qui attendait sur `feature/automations`.

| Contenu | Document | Migration |
|---|---|---|
| Reversements aux vendeurs et livreurs | `SELLER_ORDERS_DEPLOYMENT.md` | `000060` |
| Alertes de commande aux vendeurs, réponses par WhatsApp | `SELLER_ORDERS_DEPLOYMENT.md` | `000061` |
| Inscription client ou fournisseur par WhatsApp, boutique créée à l'inscription | `../architecture/WHATSAPP_SIGNUP.md` | aucune |
| Demandes de pro forma d'entreprise (lot 1) | `../architecture/PROCUREMENT.md` | `000062` |

Les trois migrations ajoutent des tables sans toucher à l'existant. Aucun nouveau réglage obligatoire (`SELLER_ORDER_REMINDER_MINUTES` vaut 120 par défaut).

## Vérifié sur le serveur le 2026-12-10 (lecture seule)

- Version `3b7901e` (`feature/automations`), aucun fichier suivi modifié.
- Six services et les deux bases en marche ; 57 Go libres ; sauvegardes du jour.

## Étapes

```bash
# sur le poste de travail
git push origin feature/procurement

# sur le serveur
cd ~/trezutil
git fetch origin feature/procurement
git checkout -B feature/procurement origin/feature/procurement
bash scripts/ops/deploy.sh --check
bash scripts/ops/deploy.sh        # sauvegarde, construction, migrations, démarrage
```

## Après

- Six services sans erreur, `readyz` répond, passerelle avec `TRUSTED_PROXY_HOPS=1`.
- Tables des reversements, des commandes vendeurs et `procurement_*` présentes.
- Sans connexion, `401` sur `/api/v1/admin/payouts`, `/api/v1/sellers/payouts` et `/api/v1/procurement/companies`.
- `/procurement` et `/proforma` : `200`, avec `X-Robots-Tag: noindex`.
- `bash scripts/ops/check-seo.sh`.
- Essais réels : une petite commande à une boutique d'essai (`accepter`, puis `remise`) ; une demande de pro forma avec deux numéros d'équipe et trois numéros fournisseurs.

## Aussi dans cette version

La lecture `GET /api/v1/auth/users/me` ne compte plus dans la limite des connexions (40 par minute et par adresse), qui affichait « Se connecter » à des personnes connectées partageant une adresse. Les demandes de code et la connexion gardent la même limite.

## Décisions encore ouvertes (aucune ne bloque le déploiement)

- Mettre en pause les offres de démonstration : `scripts/ops/hide-demo-offers.sh` compte seulement tant qu'on ne lui passe pas `--apply`.
- Deux anciennes commandes payées (`CE8A15`, `656C6E`) restent à servir ou à rembourser.

## Retour arrière

`bash scripts/ops/rollback.sh`. Les nouvelles tables peuvent rester : la version précédente les ignore. Ne pas les supprimer.
