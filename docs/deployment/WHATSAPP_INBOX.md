# File des messages WhatsApp entrants

Pour les personnes qui exploitent Trezutil.

## Principe

1. Le webhook vérifie la signature, **enregistre** les messages dans `whatsapp_inbox`, puis répond `200`. Si
   l'enregistrement échoue, il répond `500` : le prestataire renvoie le message.
2. Un traitement lit la file : un message à la fois par expéditeur, dans l'ordre d'arrivée ; les expéditeurs
   différents sont traités en parallèle (4 à la fois).
3. En cas d'échec : nouvel essai après 5 s, 20 s puis 1 min. Au quatrième échec, le message est mis de côté
   (`dead`) et l'expéditeur est invité à vérifier ses achats avant de recommencer.
4. Après un arrêt du service, un message resté `processing` plus de 3 minutes est repris.
5. Un message dont le traitement s'est arrêté **après** avoir été enregistré dans la conversation mais **avant** sa
   réponse n'est **pas rejoué** (une commande ou un paiement ne doit pas être lancé deux fois) : il passe en `dead`.
6. Les messages traités sont effacés après 30 jours. Les messages `dead` restent jusqu'à une action humaine.

## Surveiller

Journaux du service de conversation (champ `event`) :

| `event` | Sens | Action |
|---|---|---|
| `whatsapp_message_retry` | un essai a échoué | surveiller si répété |
| `whatsapp_message_dead` | abandonné après tous les essais | examiner, prévenir le client |
| `whatsapp_message_interrupted` | arrêt en cours de traitement | vérifier commandes et paiements du client |
| `whatsapp_reply_failed` | traité, réponse non envoyée | vérifier Kapso et la fenêtre de 24 h |
| `whatsapp_sender_limited` | un expéditeur dépasse `WHATSAPP_SENDER_LIMIT` (60 par 10 min) | surveiller un abus |
| `whatsapp_inbox_unreadable` | la file ne peut pas être lue | vérifier PostgreSQL |

## Requêtes (lecture seule)

```sql
-- État de la file
SELECT status, reply_status, count(*), min(received_at) FROM whatsapp_inbox GROUP BY 1, 2 ORDER BY 1, 2;
-- Messages mis de côté (les numéros sont des données personnelles : ne pas les copier ailleurs)
SELECT seq, received_at, attempts, last_error FROM whatsapp_inbox WHERE status = 'dead' ORDER BY seq DESC LIMIT 50;
```

## Rejouer un message mis de côté

À faire seulement après avoir vérifié que l'action demandée n'a pas eu lieu (commande, réservation, paiement) :

```sql
UPDATE whatsapp_inbox SET status = 'pending', attempts = 0, available_at = NOW(), finished_at = NULL WHERE seq = <seq> AND status = 'dead';
```

## Limites

- Les statuts de livraison de WhatsApp (envoyé, remis, lu) ne sont pas encore suivis : le webhook Kapso ne transmet
  que les messages reçus.
- `reply_status = 'sent'` signifie « accepté par Kapso », pas « remis au destinataire ».
- Le résultat d'un paiement est surveillé pendant 5 minutes. Les paiements encore à annoncer sont enregistrés
  (`whatsapp_payment_watches`) et repris au redémarrage pendant 24 heures ; au-delà, le client peut écrire « vérifier ».
  Un arrêt juste après l'envoi peut faire annoncer deux fois le même résultat.

## Retour arrière

Revenir à l'image précédente suffit : la table reste et n'est simplement plus lue. Les messages encore `pending` ne
sont alors pas traités ; les lister avant le retour arrière.
