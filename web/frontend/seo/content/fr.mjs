/*
 * French pages. Written for people who search for a real answer; nothing about local law, prices, volumes, named
 * businesses or statistics is stated, because none of it was verified. What is said about Trezutil describes what the
 * product does today (docs/PRODUCT_SPEC.md, the legal drafts, the code); delivery is not described as available.
 */

const D = '2026-12-06'

export const frPages = [
  {
    id: 'fr-home', lang: 'fr', type: 'landing', path: '/fr/', reviewed: true, published: D, updated: D,
    alternates: { en: '/en/' },
    title: 'Trezutil — achète, vends ou fais réaliser, par conversation',
    description: 'Dis ce dont tu as besoin : Trezutil trouve les fournisseurs, compare les offres, négocie et t’accompagne jusqu’à la décision, sur le web et WhatsApp.',
    h1: 'Dis ce que tu veux acheter, vendre ou faire réaliser',
    intro: 'Trezutil est une plateforme de commerce par la conversation. Tu exprimes ton besoin avec tes mots, sur le site ou sur WhatsApp. Trezutil organise la recherche, la comparaison et la négociation. **Tu décides.**',
    sections: [
      {
        h2: 'Ce que Trezutil fait pour toi',
        list: [
          '**Trouver** des produits, des services, des logements ou des prestataires correspondant à ce que tu écris, sans avoir à fouiller des catalogues.',
          '**Comparer** les offres reçues : prix, conditions, niveau de confiance du fournisseur, pour choisir en connaissance de cause.',
          '**Négocier** : tu fixes le prix que tu vises et ton plafond ; Trezutil demande aux fournisseurs et te présente leurs réponses. Ton plafond n’est jamais communiqué aux fournisseurs.',
          '**Organiser** : commande, paiement par mobile money ou par carte, suivi, et opérations qui demandent plusieurs étapes.',
        ],
      },
      {
        h2: 'Une règle simple : rien ne se fait sans ton accord',
        paragraphs: [
          'Avant toute action qui engage quelque chose (envoyer une demande, accepter une offre, payer), Trezutil te dit précisément ce qui va se passer et attend ton « oui ». Tu peux refuser ou changer d’avis à chaque étape.',
          'Les fournisseurs sont présentés avec un niveau de confiance qui dépend des vérifications effectuées. Ce niveau est une aide à la décision, pas une garantie : lis toujours les conditions de l’offre. Notre guide [Comment trouver un fournisseur fiable](/fr/guides/trouver-un-fournisseur-fiable/) explique quoi vérifier.',
        ],
      },
      {
        h2: 'Pour qui ?',
        paragraphs: [
          '**Pour les acheteurs** : particuliers et entreprises qui veulent gagner du temps et acheter à un meilleur prix, ou trouver un prestataire sérieux.',
          '**Pour les fournisseurs** : commerçants, prestataires de services et entreprises qui veulent recevoir des demandes réelles, répondre aux demandes de prix et publier leurs offres. Un fournisseur peut publier un produit en envoyant une photo et quelques lignes sur WhatsApp ; Trezutil structure l’annonce, et elle n’est publiée qu’après son accord.',
        ],
      },
      {
        h2: 'Comment commencer',
        steps: [
          'Ouvre Trezutil sur le site ou écris sur WhatsApp.',
          'Décris ton besoin en une phrase : « un téléphone à moins de 200 dollars », « un électricien disponible demain », « une salle pour un anniversaire ».',
          'Compare les réponses, négocie si tu veux, puis décide.',
        ],
        paragraphs: ['Le détail est dans [Comment ça marche](/fr/comment-ca-marche/).'],
      },
    ],
    faq: [
      { q: 'Trezutil est-il un site de petites annonces ?', a: 'Non. Tu n’as pas à parcourir des annonces : tu décris ton besoin et Trezutil organise la recherche, la comparaison et la négociation avec les fournisseurs.' },
      { q: 'Faut-il payer pour discuter avec Trezutil ?', a: 'La conversation ne sert pas de monnaie. Les crédits financent les actions à valeur ajoutée, pas le simple fait de parler.' },
      { q: 'Trezutil fonctionne-t-il sur WhatsApp ?', a: 'Oui. Tu peux écrire à Trezutil sur WhatsApp ou utiliser le site : c’est la même conversation et les mêmes règles.' },
      { q: 'Trezutil me garantit-il la fiabilité d’un fournisseur ?', a: 'Trezutil affiche un niveau de confiance fondé sur les vérifications faites, mais ce n’est pas une garantie. Vérifie toujours les conditions avant de payer.' },
    ],
    related: ['fr-how', 'fr-guides'],
    cards: [
      { href: '/fr/comment-ca-marche/', title: 'Comment ça marche', text: 'Les étapes, de ton besoin à ta décision.' },
      { href: '/fr/guides/', title: 'Guides et conseils', text: 'Acheter sans se tromper, comparer, négocier.' },
    ],
  },

  {
    id: 'fr-how', lang: 'fr', type: 'howto', path: '/fr/comment-ca-marche/', reviewed: true, published: D, updated: D,
    alternates: { en: '/en/how-it-works/' },
    title: 'Comment fonctionne Trezutil ? De ton besoin à ta décision',
    description: 'Les étapes de Trezutil : exprimer un besoin, recevoir des offres comparées, négocier, confirmer, payer. Sur le web ou sur WhatsApp.',
    h1: 'Comment fonctionne Trezutil',
    intro: 'Trezutil remplace la recherche dans des catalogues par une conversation. Voici ce qui se passe, étape par étape, du moment où tu écris jusqu’à ta décision.',
    breadcrumb: [],
    sections: [
      { h2: '1. Tu exprimes ton besoin', paragraphs: ['Tu écris comme tu parlerais à un ami : ce que tu cherches, ton budget, l’endroit, la date. Pas de formulaire. Si une information importante manque, Trezutil te pose une question courte plutôt que de deviner.'] },
      { h2: '2. Trezutil cherche et compare', paragraphs: ['Trezutil interroge les offres publiées par les fournisseurs et te présente celles qui correspondent, avec le prix, l’emplacement et le niveau de confiance du fournisseur. Tu peux affiner : « moins cher », « plus près de Gombe », « en dollars ».', 'La comparaison repose sur des critères que tu peux lire : prix, emplacement, niveau de confiance.'] },
      { h2: '3. Tu négocies, si tu veux', paragraphs: ['Pour un produit dont le prix te semble élevé, tu peux lancer une négociation. Tu indiques le prix visé et le maximum que tu accepterais. Trezutil envoie la demande aux fournisseurs choisis, leur laisse un délai pour répondre et te présente leurs propositions.', 'Ton maximum reste confidentiel. Aucune offre n’est acceptée sans ta confirmation.'] },
      { h2: '4. Tu confirmes, puis tu paies', paragraphs: ['Chaque action importante est résumée en une phrase, puis attend ton accord. Pour payer, tu peux utiliser un mobile money (M-Pesa, Airtel Money, Orange Money) depuis la conversation, ou une carte sur le site. Tu ne communiques jamais ton code secret dans la conversation.'] },
      { h2: '5. Les opérations en plusieurs étapes', paragraphs: ['Organiser un événement, comparer plusieurs prestataires, acheter dans plusieurs boutiques : Trezutil découpe ces opérations en étapes que tu peux suivre et valider une à une.'] },
      {
        h2: 'Sur le web ou sur WhatsApp',
        paragraphs: ['C’est la même conversation sur les deux. Tu peux commencer sur WhatsApp et poursuivre sur le site, ou l’inverse. Pour te connecter, un code est envoyé sur ton numéro WhatsApp.'],
        list: ['Sur le site : historique, commandes, comparaisons et suivi au même endroit.', 'Sur WhatsApp : rapide, sans rien installer.'],
      },
      { h2: 'Et si tu vends ?', paragraphs: ['Les fournisseurs inscrivent leur entreprise, publient leurs offres et répondent aux demandes de prix depuis le site ou depuis WhatsApp. Publier une offre sur WhatsApp : tu envoies une photo et quelques lignes (nom, prix, détails) ; Trezutil les range dans une annonce structurée, te la montre et ne la publie qu’après ton « oui ».'] },
    ],
    related: ['fr-home', 'fr-guides'],
  },

  {
    id: 'fr-guides', lang: 'fr', type: 'guides-index', path: '/fr/guides/', reviewed: true, published: D, updated: D,
    title: 'Guides et conseils pour acheter, comparer et négocier — Trezutil',
    description: 'Des guides pratiques pour acheter en ligne en sécurité, trouver un fournisseur fiable, comparer les prix, négocier et repérer les offres frauduleuses.',
    h1: 'Guides et conseils',
    intro: 'Des réponses concrètes aux questions qu’on se pose avant d’acheter ou de choisir un prestataire. Chaque guide est écrit pour être utile avec ou sans Trezutil.',
    sections: [{ h2: 'Pour acheter sans se tromper', paragraphs: ['Commence par le guide sur la sécurité des achats en ligne, puis celui sur les offres frauduleuses : ce sont les deux qui évitent le plus de mauvaises surprises.'] }],
    cards: [
      { href: '/fr/guides/acheter-en-ligne-en-securite/', title: 'Acheter en ligne en toute sécurité', text: 'Les réflexes à avoir avant de payer à un inconnu.' },
      { href: '/fr/guides/reconnaitre-une-offre-frauduleuse/', title: 'Reconnaître une offre frauduleuse', text: 'Les signaux d’alerte et ce qu’il faut faire.' },
      { href: '/fr/guides/trouver-un-fournisseur-fiable/', title: 'Trouver un fournisseur fiable', text: 'Ce qu’on peut vérifier avant de commander.' },
      { href: '/fr/guides/comparer-les-prix/', title: 'Comparer les prix avant d’acheter', text: 'Comparer des offres vraiment comparables.' },
      { href: '/fr/guides/negocier-le-prix/', title: 'Négocier le prix d’un produit', text: 'Une méthode simple, sans conflit.' },
    ],
    related: ['fr-home'],
  },

  {
    id: 'fr-g-securite', lang: 'fr', type: 'guide', path: '/fr/guides/acheter-en-ligne-en-securite/', reviewed: true, published: D, updated: D,
    breadcrumb: [{ name: 'Guides', path: '/fr/guides/' }],
    title: 'Comment acheter en ligne en toute sécurité ? Les bons réflexes',
    description: 'Avant de payer à un vendeur que tu ne connais pas : les vérifications simples qui évitent la plupart des arnaques, du choix du vendeur au paiement.',
    h1: 'Comment acheter en ligne en toute sécurité ?',
    intro: 'Acheter à distance, c’est faire confiance à quelqu’un que tu ne vois pas. La bonne nouvelle : quelques réflexes simples écartent la grande majorité des mauvaises surprises. Les voici, dans l’ordre où ils servent.',
    sections: [
      { h2: 'Avant de choisir : vérifie qui est le vendeur', paragraphs: ['Un vendeur sérieux a une existence que tu peux recouper. Cherche son nom, son numéro, son activité ailleurs que dans l’annonce : une boutique physique que tu peux situer, des clients qui le connaissent, un historique visible.'], list: ['Demande son nom complet et celui de son entreprise, puis vérifie qu’ils sont cohérents d’un message à l’autre.', 'Méfie-toi d’un compte tout neuf qui propose des prix très inférieurs à ceux du marché.', 'Sur Trezutil, le niveau de confiance affiché indique les vérifications faites sur le fournisseur. C’est une aide, pas une garantie.'] },
      { h2: 'Fais confirmer l’offre par écrit', paragraphs: ['Ce qui n’est pas écrit se discute après. Avant de payer, assure-toi que le prix, la quantité, la marque ou le modèle, l’état (neuf ou occasion), le délai et les conditions de retour sont écrits dans un message que tu peux relire.', 'Si une information change entre l’annonce et la conversation, demande pourquoi avant d’avancer.'] },
      { h2: 'Choisis un moyen de paiement qui te protège', paragraphs: ['Plus le paiement est irréversible, plus la confiance doit être solide. Évite de payer la totalité à l’avance à un vendeur inconnu pour une somme importante : propose un paiement en deux temps ou une remise en main propre contre paiement quand c’est possible.', 'Ne communique jamais ton code secret de mobile money ni les chiffres de ta carte à quelqu’un qui te les demande par message. Un paiement légitime te demande une validation sur ton téléphone ou sur une page de paiement, jamais ton code dans une conversation.'] },
      { h2: 'Méfie-toi de la pression', paragraphs: ['« Dernier article », « réponds tout de suite », « envoie maintenant ou je vends à un autre » : l’urgence est le premier outil de ceux qui veulent t’empêcher de réfléchir. Un bon vendeur supporte que tu prennes une heure pour vérifier.'] },
      { h2: 'À la réception : contrôle avant de valider', paragraphs: ['Vérifie le produit devant la personne qui te le remet quand c’est possible : il fonctionne, il correspond à ce qui était annoncé, rien ne manque. Garde l’emballage, les messages et la preuve de paiement jusqu’à ce que tu sois satisfait.'] },
      { h2: 'Les achats entre particuliers : la remise en main propre', paragraphs: ['Pour un achat d’occasion, la rencontre est souvent la meilleure protection, à condition de bien la préparer. Choisis un lieu public et fréquenté, de jour si possible, et viens accompagné quand la somme est importante.', 'Teste l’objet sur place (allume-le, essaie-le, regarde les numéros de série et les accessoires) et ne paie qu’une fois satisfait. Si le vendeur refuse que tu vérifies, c’est une raison suffisante de renoncer.'] },
      { h2: 'En résumé : cinq questions avant de payer', list: ['Sais-je vraiment qui est le vendeur ?', 'Les conditions sont-elles écrites ?', 'Le moyen de paiement est-il normal et sans demande de code secret ?', 'Ai-je comparé avec d’autres offres ?', 'Ai-je pris le temps de réfléchir, sans me laisser presser ?'] },
      { h2: 'Si quelque chose ne va pas', paragraphs: ['Garde les preuves (messages, photos, reçus) et contacte d’abord le vendeur par écrit. Si le problème porte sur une commande passée par Trezutil, signale-le dans la conversation : les échanges et l’historique de la commande permettent de reconstituer ce qui s’est passé.'] },
    ],
    related: ['fr-g-fraude', 'fr-g-fournisseur'],
  },

  {
    id: 'fr-g-fraude', lang: 'fr', type: 'guide', path: '/fr/guides/reconnaitre-une-offre-frauduleuse/', reviewed: true, published: D, updated: D,
    breadcrumb: [{ name: 'Guides', path: '/fr/guides/' }],
    title: 'Comment reconnaître une offre commerciale frauduleuse ?',
    description: 'Prix trop beaux, pression, paiement détourné, identité floue : les signaux qui doivent t’alerter avant d’acheter, et que faire si tu as un doute.',
    h1: 'Comment reconnaître une offre commerciale frauduleuse ?',
    intro: 'Les arnaques changent de forme, mais elles reposent presque toujours sur les mêmes ressorts : un prix irrésistible, de l’urgence, et un paiement demandé d’une façon inhabituelle. Apprendre à les repérer protège mieux qu’une liste de cas particuliers.',
    sections: [
      { h2: 'Un prix trop beau pour être vrai', paragraphs: ['Si une offre est très en dessous de ce que proposent les autres vendeurs pour le même produit, demande-toi pourquoi. Il existe des raisons légitimes (fin de série, déstockage), mais c’est aussi l’appât le plus courant. Compare toujours avec au moins deux autres offres : notre guide sur [la comparaison des prix](/fr/guides/comparer-les-prix/) explique comment.'] },
      { h2: 'Les signaux d’alerte', list: [
        'Le vendeur refuse tout contact autre que la messagerie, ou ne veut pas dire où il se trouve.',
        'Les photos sont des images de catalogue, ou la même photo apparaît chez d’autres vendeurs.',
        'On te demande de payer à l’avance la totalité, ou de payer « des frais » (dédouanement, assurance, déblocage) pour recevoir ton achat.',
        'On te demande ton code secret, un code reçu par SMS ou WhatsApp, ou tes identifiants. Personne de légitime n’en a besoin.',
        'Le vendeur te pousse à quitter la plateforme ou la conversation pour payer ailleurs.',
        'Le ton est pressant : délai de quelques minutes, « dernière chance », menaces si tu hésites.',
        'Les informations changent d’un message à l’autre (nom, numéro, prix, état du produit).',
      ] },
      { h2: 'Pourquoi ces arnaques fonctionnent', paragraphs: ['Elles ne reposent pas sur la naïveté, mais sur des émotions : l’envie de saisir une bonne affaire, la peur de rater une occasion, le désir d’aider quelqu’un qui semble en difficulté. Un arnaqueur organise la conversation pour que tu décides vite et seul. Reconnaître cette mécanique, c’est déjà s’en défendre : dès que tu te sens pressé de décider, ralentis.'] },
      { h2: 'Le faux acompte et les faux frais', paragraphs: ['Un scénario revient souvent : on te demande un acompte pour « réserver » un produit ou un logement que tu n’as pas vu, puis de nouveaux frais apparaissent (transport, assurance, déblocage) à chaque fois que tu as payé. Une fois le premier paiement fait, il est difficile de s’arrêter, car tu veux récupérer ta mise. La règle est de ne jamais payer pour quelque chose que tu n’as pas pu vérifier, et de refuser tout frais qui n’était pas écrit dès le départ.'] },
      { h2: 'Les réflexes qui protègent', steps: [
        'Prends le temps : une offre honnête résiste à une nuit de réflexion.',
        'Fais écrire les conditions (prix, produit, délai, retour) avant tout paiement.',
        'Ne paie jamais en dehors du circuit prévu, et jamais avec ton code secret.',
        'Quand c’est possible, vérifie le produit avant de payer le solde.',
        'Parles-en à quelqu’un de confiance si la somme est importante.',
      ] },
      { h2: 'Si tu as un doute ou si tu t’es fait piéger', paragraphs: ['Arrête tout paiement. Garde les messages, les numéros, les photos et les reçus. Contacte ton opérateur de paiement ou ta banque rapidement : plus on réagit tôt, plus il y a de chances de limiter les dégâts. Prévient aussi la plateforme où tu as trouvé l’offre pour qu’elle puisse agir sur le compte concerné.', 'Sur Trezutil, les fournisseurs sont présentés avec un niveau de confiance fondé sur des vérifications, et aucune action n’est lancée sans ta confirmation. Cela réduit les risques, mais ne remplace pas ta vigilance : lis ce que tu confirmes.'] },
    ],
    related: ['fr-g-securite', 'fr-g-fournisseur'],
  },

  {
    id: 'fr-g-fournisseur', lang: 'fr', type: 'guide', path: '/fr/guides/trouver-un-fournisseur-fiable/', reviewed: true, published: D, updated: D,
    breadcrumb: [{ name: 'Guides', path: '/fr/guides/' }],
    title: 'Comment trouver un fournisseur fiable ? Ce qu’il faut vérifier',
    description: 'Identité, historique, conditions, preuves : une méthode simple pour choisir un fournisseur ou un prestataire sérieux avant de commander ou de payer.',
    h1: 'Comment trouver un fournisseur fiable ?',
    intro: 'Un bon fournisseur n’est pas seulement le moins cher : c’est celui qui livre ce qu’il promet, dans le délai annoncé, et qui reste joignable si quelque chose se passe mal. Voici ce qu’on peut vérifier avant de s’engager.',
    sections: [
      { h2: 'Savoir à qui tu as affaire', paragraphs: ['Un fournisseur fiable se laisse identifier : nom de l’entreprise, personne à contacter, numéro joignable, lieu d’activité. Si tu ne peux pas savoir qui est derrière l’offre, considère-le comme un risque.'], list: ['Demande le nom de l’entreprise et vérifie qu’il est identique partout où il apparaît.', 'Regarde depuis quand le fournisseur est actif et s’il a déjà vendu ce type de produit ou de service.', 'Quand c’est possible, passe voir le lieu ou fais-toi montrer le stock.'] },
      { h2: 'Regarder les preuves, pas les promesses', paragraphs: ['Les mots coûtent peu. Cherche des éléments concrets : photos réelles du produit ou de réalisations précédentes, références que tu peux appeler, documents (facture, bon de livraison) qu’il accepte d’émettre.'] },
      { h2: 'Les questions à poser avant de commander', list: ['Quel est le délai exact, et que se passe-t-il s’il n’est pas tenu ?', 'Que comprend le prix : transport, installation, accessoires, taxes ?', 'Puis-je voir le produit ou une réalisation similaire avant de payer le solde ?', 'Quelle garantie ou quelle reprise en cas de défaut ?', 'Quelle preuve de paiement et quel document recevrai-je (facture, reçu) ?'] },
      { h2: 'Pour un service : le devis écrit', paragraphs: ['Pour un plombier, un électricien, un traiteur ou tout prestataire, demande un devis écrit qui décrit le travail, le matériel fourni, le prix et le délai. Un prix dit à l’oral change facilement une fois le travail commencé. Précise aussi ce qui est à ta charge et ce qui ne l’est pas, pour éviter les suppléments.'] },
      { h2: 'Comparer au moins trois propositions', paragraphs: ['Une seule offre ne te dit rien sur le prix juste. Avec trois, tu vois ce qui est normal, ce qui est cher, ce qui est suspect. Le guide sur [la comparaison des prix](/fr/guides/comparer-les-prix/) détaille comment comparer ce qui est comparable.'] },
      { h2: 'Lire les conditions avant de payer', paragraphs: ['Délai de livraison ou d’intervention, garantie, retour ou remboursement, mode de paiement : tout doit être dit avant que l’argent ne bouge. Un fournisseur qui évite ces questions te donne déjà une réponse.'] },
      { h2: 'Acheter en quantité pour une entreprise', paragraphs: ['Quand tu achètes pour ton activité, les enjeux sont plus grands : un retard de livraison peut bloquer ton travail. Demande des références de clients comparables, vérifie la capacité du fournisseur à tenir le volume et prévois ce qui se passe si une partie de la commande manque. Mets le calendrier de livraison par écrit.'] },
      { h2: 'Commencer petit', paragraphs: ['Si tu ne connais pas le fournisseur, teste-le avec une petite commande avant d’engager une grosse somme. S’il tient parole sur la petite, la confiance se construit sur du concret.'] },
      { h2: 'Ce que Trezutil ajoute', paragraphs: ['Sur Trezutil, chaque fournisseur est présenté avec un niveau de confiance qui reflète les vérifications effectuées (identité de l’entreprise, documents). Tu vois ce niveau à côté de l’offre. Il t’aide à décider, mais ne dispense pas de lire les conditions. Tu peux aussi [demander à Trezutil de comparer plusieurs fournisseurs](/fr/comment-ca-marche/) et leur faire envoyer une demande de prix.'] },
    ],
    related: ['fr-g-comparer', 'fr-g-fraude'],
  },

  {
    id: 'fr-g-comparer', lang: 'fr', type: 'guide', path: '/fr/guides/comparer-les-prix/', reviewed: true, published: D, updated: D,
    breadcrumb: [{ name: 'Guides', path: '/fr/guides/' }],
    title: 'Comment comparer les prix avant d’acheter ? Méthode simple',
    description: 'Comparer des offres vraiment comparables : même produit, mêmes conditions, coût total. Une méthode en quatre étapes pour ne pas se tromper.',
    h1: 'Comment comparer les prix avant d’acheter ?',
    intro: 'Comparer, ce n’est pas choisir le plus bas prix affiché. C’est s’assurer que les offres comparées portent sur la même chose, puis regarder ce que tu paies vraiment au final.',
    sections: [
      { h2: 'Étape 1 : décris précisément ce que tu veux', paragraphs: ['Marque, modèle, taille, quantité, état neuf ou occasion, couleur : plus ta description est précise, plus les offres seront comparables. « Un téléphone » ne se compare pas ; « tel modèle, 128 Go, neuf » oui.'] },
      { h2: 'Étape 2 : rassemble au moins trois offres', paragraphs: ['Un seul prix n’a pas de sens ; deux donnent une direction ; trois commencent à dessiner un prix normal. Note pour chacune le nom du vendeur, le prix, ce qui est inclus et les conditions.'] },
      { h2: 'Étape 3 : calcule le coût total', paragraphs: ['Le prix affiché n’est pas toujours le prix payé. Ajoute ce qui peut s’y ajouter :'], list: ['la livraison ou le transport, ou ton déplacement pour aller chercher le produit ;', 'les frais de paiement éventuels ;', 'la garantie ou l’absence de garantie ;', 'le délai : un produit moins cher mais reçu trois semaines plus tard n’a pas la même valeur.'] },
      { h2: 'Les pièges de la comparaison', list: ['Comparer un produit neuf avec un produit d’occasion, ou une marque connue avec une imitation.', 'Oublier la devise : un prix en dollars et un prix en francs se comparent après conversion, au même taux.', 'Se fier à un prix « à partir de » qui ne correspond pas à la version que tu veux.', 'Comparer des quantités différentes sans ramener le prix à l’unité.'] },
      { h2: 'Comparer des services : les devis', paragraphs: ['Pour un service, le prix seul ne dit presque rien. Compare ce que chaque devis comprend (matériel, déplacement, durée, garantie du travail), puis demande à chaque prestataire de chiffrer exactement la même prestation. C’est la seule manière d’obtenir des devis comparables.'] },
      { h2: 'Garder une trace', paragraphs: ['Note les offres dans un tableau simple ou dans une conversation que tu peux relire : vendeur, prix, ce qui est inclus, date et nom de la personne qui t’a répondu. Les prix changent ; savoir ce qu’on t’a annoncé et quand te donne un appui si le vendeur modifie ses conditions. C’est aussi utile pour comparer à nouveau quelques semaines plus tard, quand tu auras besoin de racheter.'] },
      { h2: 'Étape 4 : pèse la confiance', paragraphs: ['Entre deux offres proches, préfère celle du fournisseur le plus fiable. Une petite économie ne vaut pas le risque de ne rien recevoir. Notre guide pour [trouver un fournisseur fiable](/fr/guides/trouver-un-fournisseur-fiable/) t’aide à juger.'] },
      { h2: 'Quand arrêter de comparer', paragraphs: ['Comparer a un coût : ton temps. Pour un petit achat, trois offres suffisent. Pour un achat important, prends plus de temps, mais fixe-toi une date de décision, sinon tu risques de repousser indéfiniment. Si deux offres sont presque équivalentes, choisis celle dont les conditions sont les plus claires.'] },
      { h2: 'Gagner du temps avec Trezutil', paragraphs: ['Quand tu décris ton besoin à Trezutil, il te présente des offres avec le prix, l’emplacement et le niveau de confiance du fournisseur, côte à côte. Si le prix te paraît élevé, tu peux ensuite [négocier](/fr/guides/negocier-le-prix/) sans repartir de zéro.'] },
    ],
    related: ['fr-g-negocier', 'fr-g-fournisseur'],
  },

  {
    id: 'fr-g-negocier', lang: 'fr', type: 'guide', path: '/fr/guides/negocier-le-prix/', reviewed: true, published: D, updated: D,
    breadcrumb: [{ name: 'Guides', path: '/fr/guides/' }],
    title: 'Comment négocier le prix d’un produit ? Une méthode simple',
    description: 'Fixer ton prix cible et ton plafond, appuyer ta demande sur des offres comparables, rester courtois : une méthode pour négocier sans te brouiller.',
    h1: 'Comment négocier le prix d’un produit ?',
    intro: 'Négocier n’est pas marchander à l’aveugle : c’est préparer son prix, avoir de quoi le justifier, et savoir quand s’arrêter. Voici une méthode qui fonctionne dans la plupart des situations d’achat.',
    sections: [
      { h2: 'Avant de commencer : prépare deux chiffres', paragraphs: ['Ton **prix cible** est celui que tu espères obtenir. Ton **plafond** est le maximum que tu accepterais de payer : au-delà, tu renonces. Garde le plafond pour toi. Le dire au vendeur, c’est lui donner la réponse.'] },
      { h2: 'Appuie-toi sur des faits', paragraphs: ['Une demande de baisse est plus efficace quand elle est justifiée : tu as vu le même produit moins cher ailleurs, tu achètes plusieurs unités, tu paies tout de suite, ou le produit présente un défaut. Si tu n’as pas encore comparé, commence par [comparer les prix](/fr/guides/comparer-les-prix/).'] },
      { h2: 'Déroule la discussion', steps: [
        'Pose ta demande calmement, avec ton prix cible et ta raison.',
        'Écoute la réponse : le vendeur peut proposer un prix intermédiaire, un avantage (livraison offerte, accessoire) ou refuser.',
        'Fais une contre-proposition proche de ton cible, pas du prix initial.',
        'Si le prix dépasse ton plafond, remercie et pars. Rester courtois laisse la porte ouverte.',
      ] },
      { h2: 'Des phrases qui fonctionnent', list: ['« J’ai vu ce produit à tel prix ailleurs ; pouvez-vous vous aligner ? »', '« Si je prends trois unités, quel prix me faites-vous ? »', '« Je peux payer aujourd’hui ; quel est votre meilleur prix dans ce cas ? »', '« Mon budget est de tant. Que pouvez-vous me proposer dans cette limite ? »'] },
      { h2: 'Négocier un service ou un gros achat', paragraphs: ['Pour un service, la négociation porte souvent sur le contenu autant que sur le prix : retirer une option, grouper des travaux, échelonner le paiement. Pour un gros achat, demande si le vendeur accorde un avantage à un paiement rapide ou à une commande groupée.', 'Dans tous les cas, ne sacrifie pas la garantie ni les conditions de retour pour obtenir quelques points de remise.'] },
      { h2: 'Quand ne pas négocier', paragraphs: ['Certains prix sont déjà serrés, et insister peut te coûter la relation sans rien rapporter. Si le vendeur t’explique avec précision pourquoi il ne peut pas baisser et que le prix reste cohérent avec les autres offres, accepte, ou demande un avantage non financier (livraison, délai, accessoire) plutôt qu’une remise.'] },
      { h2: 'Après l’accord', paragraphs: ['Dès que vous vous êtes entendus, fais écrire l’accord : prix final, quantité, modèle ou description, délai, mode de paiement. Un accord oral se renégocie ; un accord écrit se respecte. Relis-le avant de payer.'] },
      { h2: 'Ce qui fait échouer une négociation', list: ['Une offre insultante : elle ferme la discussion au lieu de l’ouvrir.', 'Négocier sans connaître le prix du marché.', 'Céder sur la qualité ou les conditions pour un petit gain sur le prix.', 'Oublier de faire écrire l’accord final : prix, quantité, délai.'] },
      { h2: 'Négocier avec Trezutil', paragraphs: ['Pour les produits concernés, Trezutil peut mener la demande à ta place : tu indiques ton prix cible et ton plafond, il écrit aux fournisseurs, leur laisse un délai et te présente les réponses. Ton plafond n’est jamais révélé, et aucune offre n’est acceptée sans ton « oui ». Tu peux commencer en [décrivant ton besoin](/fr/comment-ca-marche/).'] },
    ],
    related: ['fr-g-comparer', 'fr-g-securite'],
  },
]
