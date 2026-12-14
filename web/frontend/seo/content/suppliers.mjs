/*
 * The page for suppliers and businesses. Every statement is something the platform does today (sign-up and documents:
 * pages/SupplierOnboarding; WhatsApp sign-up: conversation/signup_chat; paid orders: docs/architecture/SELLER_ORDERS;
 * company buying: docs/architecture/PROCUREMENT). Fees and payout terms are not set, so the page says so.
 */
const D = '2026-12-14'
const JOIN = '/login?returnTo=%2Fsupplier'
const COMPANY = '/login?returnTo=%2Fprocurement%2Fregister'

export const supplierPages = [
  {
    id: 'fr-suppliers', lang: 'fr', type: 'suppliers', path: '/fr/fournisseurs/', reviewed: true, published: D, updated: D,
    alternates: { en: '/en/suppliers/' },
    title: 'Vendre sur Trezutil : fournisseurs et entreprises',
    description: 'Inscris ton entreprise sur Trezutil : publie tes offres, reçois des demandes de prix et des commandes payées, sur le web et sur WhatsApp.',
    eyebrow: 'Fournisseurs et entreprises',
    h1: 'Vends et achète pour ton entreprise sur Trezutil',
    intro: 'Les clients décrivent leur besoin, Trezutil leur trouve des fournisseurs. Inscris ton entreprise pour recevoir leurs demandes et leurs commandes, et suis tout depuis le site ou depuis WhatsApp.',
    primary: { href: JOIN, label: 'Inscrire mon entreprise' },
    whatsapp: { label: 'M’inscrire par WhatsApp', message: 'devenir fournisseur' },
    sections: [
      { id: 'pour-qui', h2: 'Pour qui ?', cards: [
        { title: 'Commerces et sociétés', text: 'Boutiques, dépôts, grossistes, SARL, entreprises individuelles, coopératives, associations.' },
        { title: 'Restaurants', text: 'Publie ton menu avec ses options et reçois les commandes de repas.' },
        { title: 'Entreprises qui achètent', text: 'Demande des pro forma à plusieurs fournisseurs et garde la trace de ta décision.' },
      ] },
      { id: 'inscription', h2: 'S’inscrire en quatre étapes', steps: [
        '**Crée ton compte** avec ton numéro WhatsApp (un code t’est envoyé) ou avec Google.',
        '**Décris ton entreprise** : type, raison sociale, téléphone, ville, secteurs d’activité, ce que tu fournis et les communes ou villes que tu dessers.',
        '**Ajoute tes documents** : RCCM, identification nationale, NIF, pièce d’identité du responsable. PDF ou photo, 5 Mo au plus. Seuls les responsables de ton entreprise et l’équipe Trezutil les voient.',
        '**Soumets ton dossier** : l’équipe Trezutil le vérifie et te répond. S’inscrire ne veut pas dire être vérifié.',
      ] },
      { id: 'vendre', h2: 'Ce que tu peux faire', cards: [
        { title: 'Publier tes offres', text: 'Sur le site, ou en envoyant une photo et quelques lignes sur WhatsApp. Rien n’est publié sans ton « oui ».' },
        { title: 'Répondre aux demandes de prix', text: 'Tu reçois les besoins des clients et tu proposes ton prix, avec ton délai.' },
        { title: 'Traiter les commandes payées', text: 'Une alerte WhatsApp arrive : réponds « accepter », puis « prête », puis « remise » avec le code du client.' },
        { title: 'Signaler une rupture', text: 'Réponds « rupture » avec la raison : la commande est refusée et le remboursement du client est lancé.' },
        { title: 'Gérer ton activité', text: 'Stock, clients, équipe et ses rôles, statistiques, finances et relevé de reversement.' },
        { title: 'Livrer', text: 'La remise se confirme avec un code. La disponibilité des coursiers dépend de la zone.' },
      ] },
      { id: 'acheter', h2: 'Acheter pour ton entreprise', paragraphs: [
        'Un compte entreprise permet d’envoyer une demande de pro forma à **au moins trois fournisseurs**. Les offres restent cachées jusqu’à la clôture, puis tu les compares côte à côte, tu attribues, tu fais approuver et tu télécharges le procès-verbal en PDF.',
        'Ce procès-verbal garde la trace de la décision. Il ne remplace pas la vérification des règles d’achat qui s’appliquent à ton organisation.',
        `[Créer un compte entreprise pour acheter](${COMPANY})`,
      ] },
    ],
    faq: [
      { q: 'Combien ça coûte ?', a: 'Les frais facturés aux fournisseurs et les modalités de reversement ne sont pas encore publiés. Ils figureront dans les [conditions fournisseurs](/legal/fournisseurs).' },
      { q: 'Faut-il un site web ou une application ?', a: 'Non. Un numéro WhatsApp suffit pour commencer ; le site sert à tout voir au même endroit.' },
      { q: 'Comment le client paie-t-il ?', a: 'En ligne. Les alertes de commande que tu reçois concernent des commandes déjà payées.' },
      { q: 'L’inscription suffit-elle pour être vérifié ?', a: 'Non. La vérification est décidée par l’équipe Trezutil après examen de ton dossier.' },
      { q: 'Et si je n’ai pas encore de RCCM ?', a: 'Tu peux enregistrer ton entreprise et compléter ton dossier ensuite. L’écran d’inscription t’indique ce qui manque avant de pouvoir le soumettre.' },
    ],
  },
  {
    id: 'en-suppliers', lang: 'en', type: 'suppliers', path: '/en/suppliers/', reviewed: true, published: D, updated: D,
    alternates: { fr: '/fr/fournisseurs/' },
    title: 'Sell on Trezutil: suppliers and businesses',
    description: 'Register your business on Trezutil: publish your offers, receive price requests and paid orders, on the web and on WhatsApp.',
    eyebrow: 'Suppliers and businesses',
    h1: 'Sell and buy for your business on Trezutil',
    intro: 'Customers describe what they need and Trezutil finds them suppliers. Register your business to receive their requests and orders, and follow everything on the site or on WhatsApp.',
    primary: { href: JOIN, label: 'Register my business' },
    whatsapp: { label: 'Register on WhatsApp', message: 'become a supplier' },
    sections: [
      { id: 'who', h2: 'Who is it for?', cards: [
        { title: 'Shops and companies', text: 'Stores, depots, wholesalers, limited companies, sole traders, cooperatives, associations.' },
        { title: 'Restaurants', text: 'Publish your menu with its options and receive meal orders.' },
        { title: 'Businesses that buy', text: 'Ask several suppliers for quotes and keep a record of your decision.' },
      ] },
      { id: 'register', h2: 'Register in four steps', steps: [
        '**Create your account** with your WhatsApp number (you receive a code) or with Google.',
        '**Describe your business**: type, legal name, phone, city, sectors, what you supply and the areas you serve.',
        '**Add your documents**: trade register, national ID, tax number, ID of the person in charge. PDF or photo, 5 MB at most. Only your managers and the Trezutil team see them.',
        '**Submit your file**: the Trezutil team checks it and answers you. Registering does not mean being verified.',
      ] },
      { id: 'sell', h2: 'What you can do', cards: [
        { title: 'Publish your offers', text: 'On the site, or by sending a photo and a few lines on WhatsApp. Nothing is published without your “yes”.' },
        { title: 'Answer price requests', text: 'You receive what customers need and propose your price and lead time.' },
        { title: 'Handle paid orders', text: 'A WhatsApp alert arrives: accept, mark it ready, then confirm the handover with the customer’s code.' },
        { title: 'Run your business', text: 'Stock, customers, team roles, statistics, finances and the payout statement.' },
      ] },
      { id: 'buy', h2: 'Buying for your business', paragraphs: [
        'A company account sends a quote request to **at least three suppliers**. Offers stay hidden until the closing date; then you compare them, award, have it approved and download the record as a PDF.',
        'That record does not replace checking the purchasing rules that apply to your organisation.',
        `[Create a company account to buy](${COMPANY})`,
      ] },
    ],
    faq: [
      { q: 'What does it cost?', a: 'Supplier fees and payout terms are not published yet. They will appear in the [supplier terms](/legal/fournisseurs).' },
      { q: 'Do I need a website or an app?', a: 'No. A WhatsApp number is enough to start; the site shows everything in one place.' },
      { q: 'How does the customer pay?', a: 'Online. The order alerts you receive are for orders already paid.' },
    ],
  },
]
