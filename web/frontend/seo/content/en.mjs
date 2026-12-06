/* English pages: a landing page and "how it works", each paired with its French counterpart (hreflang). */
const D = '2026-12-06'

export const enPages = [
  {
    id: 'en-home', lang: 'en', type: 'landing', path: '/en/', reviewed: true, published: D, updated: D,
    alternates: { fr: '/fr/' },
    title: 'Trezutil — buy, sell or get things done by conversation',
    description: 'Say what you need: Trezutil finds suppliers, compares offers, negotiates and guides you to a decision, on the web and on WhatsApp.',
    h1: 'Say what you want to buy, sell or get done',
    intro: 'Trezutil is a commerce platform built on conversation. You describe your need in your own words, on the website or on WhatsApp. Trezutil organises the search, the comparison and the negotiation. **You decide.**',
    sections: [
      { h2: 'What Trezutil does for you', list: [
        '**Find** products, services, housing or providers matching what you write, without browsing catalogues.',
        '**Compare** the offers you receive: price, conditions and the supplier’s trust level, so you choose knowingly.',
        '**Negotiate**: you set the price you aim for and your ceiling; Trezutil asks the suppliers and shows you their answers. Your ceiling is never disclosed to suppliers.',
        '**Organise**: ordering, payment by mobile money or card, follow-up, and operations that take several steps.',
      ] },
      { h2: 'One simple rule: nothing happens without your agreement', paragraphs: [
        'Before any action that commits something (sending a request, accepting an offer, paying), Trezutil tells you exactly what will happen and waits for your “yes”. You can refuse or change your mind at every step.',
        'Suppliers are shown with a trust level that reflects the checks made on them. It is a decision aid, not a guarantee: always read the terms of an offer.',
      ] },
      { h2: 'Who is it for?', paragraphs: [
        '**Buyers**: individuals and companies who want to save time, buy at a better price or find a serious provider.',
        '**Suppliers**: merchants, service providers and businesses who want to receive real requests, answer price requests and publish their offers. A supplier can publish a product by sending a photo and a few lines on WhatsApp; Trezutil structures the listing and publishes it only after the supplier agrees.',
      ] },
      { h2: 'How to start', steps: ['Open Trezutil on the website or write on WhatsApp.', 'Describe your need in one sentence: “a phone under 200 dollars”, “an electrician available tomorrow”, “a hall for a birthday”.', 'Compare the answers, negotiate if you wish, then decide.'], paragraphs: ['The details are in [How it works](/en/how-it-works/).'] },
    ],
    faq: [
      { q: 'Is Trezutil a classified ads site?', a: 'No. You do not browse listings: you describe your need and Trezutil organises the search, the comparison and the negotiation with suppliers.' },
      { q: 'Do I pay to talk to Trezutil?', a: 'Conversation is not what is charged. Credits pay for value-adding actions, not for the simple fact of talking.' },
      { q: 'Does Trezutil work on WhatsApp?', a: 'Yes. You can write to Trezutil on WhatsApp or use the website: it is the same conversation and the same rules.' },
      { q: 'Does Trezutil guarantee a supplier is reliable?', a: 'Trezutil shows a trust level based on the checks made, but it is not a guarantee. Always check the terms before paying.' },
    ],
    cards: [{ href: '/en/how-it-works/', title: 'How it works', text: 'The steps, from your need to your decision.' }],
    related: ['en-how'],
  },
  {
    id: 'en-how', lang: 'en', type: 'howto', path: '/en/how-it-works/', reviewed: true, published: D, updated: D,
    alternates: { fr: '/fr/comment-ca-marche/' },
    title: 'How Trezutil works — from your need to your decision',
    description: 'The steps of Trezutil: state a need, receive compared offers, negotiate, confirm and pay. On the web or on WhatsApp.',
    h1: 'How Trezutil works',
    intro: 'Trezutil replaces searching through catalogues with a conversation. Here is what happens, step by step, from the moment you write to your decision.',
    breadcrumb: [],
    sections: [
      { h2: '1. You state your need', paragraphs: ['Write the way you would talk to a friend: what you are looking for, your budget, the place, the date. No form. If an important detail is missing, Trezutil asks one short question instead of guessing.'] },
      { h2: '2. Trezutil searches and compares', paragraphs: ['Trezutil looks through the offers published by suppliers and shows the ones that match, with the price, the location and the supplier’s trust level. You can refine: “cheaper”, “closer to Gombe”, “in dollars”.', 'The comparison rests on criteria you can read: price, location, trust level.'] },
      { h2: '3. You negotiate, if you want to', paragraphs: ['When a price seems high, you can start a negotiation. You give the price you aim for and the most you would accept. Trezutil sends the request to the chosen suppliers, gives them time to answer and shows you their proposals.', 'Your maximum stays confidential. No offer is accepted without your confirmation.'] },
      { h2: '4. You confirm, then you pay', paragraphs: ['Every important action is summed up in one sentence, then waits for your agreement. To pay you can use mobile money (M-Pesa, Airtel Money, Orange Money) from the conversation, or a card on the website. You never share your secret code in a conversation.'] },
      { h2: '5. Operations in several steps', paragraphs: ['Organising an event, comparing several providers, buying from several shops: Trezutil splits these operations into steps you can follow and approve one by one.'] },
      { h2: 'On the web or on WhatsApp', paragraphs: ['It is the same conversation on both. You can start on WhatsApp and continue on the website, or the other way round. To sign in, a code is sent to your WhatsApp number.'], list: ['On the website: history, orders, comparisons and follow-up in one place.', 'On WhatsApp: quick, nothing to install.'] },
      { h2: 'And if you sell?', paragraphs: ['Suppliers register their business, publish offers and answer price requests from the website or from WhatsApp. To publish an offer on WhatsApp you send a photo and a few lines (name, price, details); Trezutil turns them into a structured listing, shows it to you and publishes it only after your “yes”.'] },
    ],
    related: ['en-home'],
  },
]
