# International SEO

## What exists
- `/fr/` and `/en/` with their counterparts linked in **both directions** with `hreflang` (`fr`, `en`, `x-default`) in the page head and in the sitemap. A test checks reciprocity.
- Metadata and visible text are written per language; the English pages are real translations, not machine output.
- The app's own language switch (browser-side) is unchanged; language is not in app URLs.
- `og:locale` is `fr_CD` for French pages and `en_US` for English.

## Choices
- Language, not country, in the address (`/fr/`, `/en/`, later `/pt/`). A country-specific variant (`fr-CD`, `fr-CG`…) is added only when the content really differs.
- `x-default` points to the app home for the root, and to the French page for paired pages.
- The root `/` remains the app; `/fr/` and `/en/` are static landing pages with their own canonicals.

## Portuguese
Not published: no translation exists. Add `/pt/` only with a reviewed translation (Angola, Mozambique are the relevant
markets). Until then it is listed as a draft.

## Markets — readiness (do not publish country pages ahead of this)
| Market | Language | Service operating? | Action before any page |
|---|---|---|---|
| DR Congo | fr | yes (Kinshasa first) | local pages need verified data |
| Congo-Brazzaville | fr | not confirmed | do not claim; prepare nothing public |
| Angola | pt | no | needs Portuguese + operation |
| Cameroon, Côte d'Ivoire, Senegal | fr | no | needs operation, payment methods, suppliers |
| Rwanda, Kenya, Nigeria | en | no | needs operation, local payments |

A page for a country appears only when suppliers there can really serve buyers and the payment and WhatsApp flows work.
Guides (safe buying, comparing, negotiating) are language-level, not country-level, and can serve every French-speaking market honestly.

## Checklist for adding a language or country
1. Reviewed translation of landing, how-it-works, guides.
2. Pages listed as alternates of their counterparts (both directions) — the gate rejects one-way alternates.
3. Local facts verified by someone on the ground.
4. Sitemap and Search Console international targeting reviewed (hreflang only; no country targeting for generic TLD unless needed).
