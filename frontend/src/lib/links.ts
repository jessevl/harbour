/**
 * @file links.ts
 * @description Web addresses in text and the map link for a place. `splitLinks` cuts text at `http` and `https` addresses (and nothing else: no `javascript:` or `mailto:`), so a caller can make them clickable; `mapLink` gives the place's link for the device's own maps app (`geo:` on Android, Apple Maps on an iPhone or iPad, the OpenStreetMap search on a desktop), or the address itself when the place is one. Both are plain links the person opens: nothing is fetched, and the place goes to a map service only when the person follows the link.
 * Used by: LinkedText (mail bodies, event notes), the event panel's place row and the read-only event view.
 */
import { currentMapsDevice, type MapsDevice } from './mapsDevice';

const URL_PATTERN = /(https?:\/\/[^\s<>"')\]]+[^\s<>"')\].,;:!?])/g;

/** The text cut at its web addresses: odd positions are addresses, even ones are the text around them. */
export function splitLinks(text: string): string[] {
  return text.replace(/\r\n/g, '\n').split(URL_PATTERN);
}

/** The web addresses in a text, in order, once each. */
export function linksIn(text: string): string[] {
  return [...new Set(splitLinks(text).filter((_, i) => i % 2 === 1))];
}

/** Where a place opens: its own address when it is one, else the link for the device's maps app; null for an empty place. */
export function mapLink(place: string, device: MapsDevice = currentMapsDevice()): string | null {
  const text = place.trim();
  if (text === '') return null;
  const own = linksIn(text)[0];
  if (own && own === text) return own;
  const q = encodeURIComponent(text);
  if (device === 'android') return `geo:0,0?q=${q}`;
  if (device === 'ios') return `https://maps.apple.com/?q=${q}`;
  return `https://www.openstreetmap.org/search?query=${q}`;
}
