/*
 * Pages that are NOT published, and why. They are neither rendered nor in the sitemap. A page leaves this list by being
 * moved to fr.mjs / en.mjs with real content, a review, and a pass through the quality gate (quality.mjs).
 */
export const drafts = [
  { path: '/fr/livraison-kinshasa/', reason: 'The delivery service is not live yet; a page about it would promise something users cannot get.' },
  { path: '/fr/services-a-kinshasa/', reason: 'Needs verified local information (which service categories have real, verified providers).' },
  { path: '/fr/acheter-telephone-kinshasa/', reason: 'Needs real, current offers and verified local content; a generic page would be thin.' },
  { path: '/fr/location-maison-kinshasa/', reason: 'Needs verified listings and local guidance; no invented market information.' },
  { path: '/fr/guides/comment-organiser-un-anniversaire-a-kinshasa/', reason: 'Needs researched, verified local practical information.' },
  { path: '/pt/', reason: 'Portuguese is not translated yet; see docs/seo/INTERNATIONAL_SEO.md.' },
]
