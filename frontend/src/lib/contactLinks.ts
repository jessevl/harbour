/**
 * @file contactLinks.ts
 * @description The one place that builds `mailto:` and `tel:` links from addresses and numbers that came from a card, an invitation or a place. An address is percent-encoded (the `@` stays), so `?`, `&` and `#` in it can never open a `bcc`, `body` or other header of the draft; a number keeps only dialling characters.
 * Used by: contacts (card detail, list, menus), the event menu, the place card.
 */

/** One address, encoded so it stays one address in the path of a mailto link. */
function encodeAddress(address: string): string {
  return encodeURIComponent(address.trim()).replace(/%40/g, '@');
}

/** A mailto link for one or more addresses, with an optional subject; empty addresses are dropped. */
export function mailtoHref(addresses: string | readonly string[], subject?: string): string {
  const list = (typeof addresses === 'string' ? [addresses] : addresses).map((a) => a.trim()).filter((a) => a !== '');
  const to = list.map(encodeAddress).join(',');
  return subject === undefined ? `mailto:${to}` : `mailto:${to}?subject=${encodeURIComponent(subject)}`;
}

/** A tel link: only digits, `+`, `*` and `#` are kept, so nothing else can ride along. */
export function telHref(number: string): string {
  return `tel:${number.replace(/[^0-9+*#]/g, '')}`;
}
