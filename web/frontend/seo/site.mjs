/*
 * What the public pages say about Trezutil, in one place. Everything here is a fact the repository or the owner
 * established: nothing about an address, a company registration, a social account or a rating is invented. A fact that
 * is not known is left out of the pages and of the structured data (see docs/seo/SEO_ARCHITECTURE.md).
 */

export const SITE = {
  url: (process.env.SITE_URL || 'https://trezutil.com').replace(/\/+$/, ''),
  name: 'Trezutil',
  legalName: null, // the company that operates Trezutil is not set yet (docs/legal/LEGAL_CHECKLIST.md): never invented
  tagline: 'Tu exprimes ton besoin. Trezutil organise. Tu décides.',
  description: 'Trezutil trouve les fournisseurs, compare les offres, négocie et t’accompagne jusqu’à la décision : achats, services, logements, événements, sur le web et sur WhatsApp.',
  logo: '/brand/app-icon-512.png',
  ogImage: '/og/trezutil-og.png',
  // The public WhatsApp number comes from the same variable as the app's buttons; without it the pages carry no WhatsApp link.
  whatsapp: (process.env.VITE_WHATSAPP_NUMBER || '').replace(/\D/g, ''),
  // Languages with real pages. Portuguese is prepared in docs/seo/INTERNATIONAL_SEO.md but has no page until it is translated.
  languages: ['fr', 'en'],
  // Social profiles: none is verified yet, so none is declared.
  sameAs: [],
}

export const NAV = {
  fr: [
    { href: '/fr/comment-ca-marche/', label: 'Comment ça marche' },
    { href: '/fr/guides/', label: 'Guides' },
    { href: '/fr/fournisseurs/', label: 'Fournisseurs' },
    { href: '/', label: 'Ouvrir Trezutil' },
  ],
  en: [
    { href: '/en/how-it-works/', label: 'How it works' },
    { href: '/en/suppliers/', label: 'Suppliers' },
    { href: '/', label: 'Open Trezutil' },
  ],
}

export const UI = {
  fr: {
    cta: 'Dis-nous ton besoin',
    ctaText: 'Quel est ton besoin ? Trezutil t’accompagne.',
    open: 'Parler à Trezutil',
    whatsapp: 'Écrire sur WhatsApp',
    whatsappMessage: 'Bonjour Trezutil, j’ai un besoin :',
    related: 'À lire aussi',
    updated: 'Mis à jour le',
    breadcrumbHome: 'Accueil',
    footer: 'Trezutil — le commerce par la conversation.',
    legal: 'Mentions et conditions',
    guides: 'Guides et conseils',
    skip: 'Aller au contenu',
    notFoundTitle: 'Page introuvable — Trezutil',
    notFound: 'Cette page n’existe pas (ou plus).',
    notFoundLink: 'Retourner à l’accueil',
  },
  en: {
    cta: 'Tell us what you need',
    ctaText: 'What do you need? Trezutil helps you.',
    open: 'Talk to Trezutil',
    whatsapp: 'Write on WhatsApp',
    whatsappMessage: 'Hello Trezutil, I need:',
    related: 'Keep reading',
    updated: 'Updated',
    breadcrumbHome: 'Home',
    footer: 'Trezutil — commerce through conversation.',
    legal: 'Legal notice and terms',
    guides: 'Guides',
    skip: 'Skip to content',
    notFoundTitle: 'Page not found — Trezutil',
    notFound: 'This page does not exist (any more).',
    notFoundLink: 'Back to the home page',
  },
}
