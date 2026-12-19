/**
 * @file videoLink.ts
 * @description The address of an event's video call (Teams, Meet, Zoom, Whereby, Jitsi), for its **Join** button: read from the provider's conference link (the server's `conference` of an object, or an instance's `video`), the URL property, the place and the notes, in that order, and only on a known service, so Join never opens an unknown site. Nothing is fetched; the person follows the link in a new tab. The rules are pinned by shared/video-vectors.json, which the server's `videolink` package runs too.
 * Used by: the event panel, the week and day blocks, the Agenda rows and the phone's day list (through ui/VideoJoin).
 */

export type VideoService = 'Teams' | 'Meet' | 'Zoom' | 'Whereby' | 'Jitsi';

export interface VideoLink {
  url: string;
  service: VideoService;
}

export interface VideoSources {
  conference?: string | undefined;
  url?: string | undefined;
  location?: string | undefined;
  description?: string | undefined;
}

/** Known services by host; a host matches itself and its subdomains. */
const SERVICES: ReadonlyArray<readonly [string, VideoService]> = [
  ['teams.microsoft.com', 'Teams'],
  ['teams.live.com', 'Teams'],
  ['gov.teams.microsoft.us', 'Teams'],
  ['meet.google.com', 'Meet'],
  ['zoom.us', 'Zoom'],
  ['zoomgov.com', 'Zoom'],
  ['whereby.com', 'Whereby'],
  ['meet.jit.si', 'Jitsi'],
  ['8x8.vc', 'Jitsi'],
];

const BREAKS = /[\s<>"'()[\]{}]+/;

/** One word as an address on a known service, or null. */
function check(word: string): VideoLink | null {
  const lower = word.toLowerCase();
  let rest = word;
  let full = word;
  if (lower.startsWith('https://')) rest = word.slice(8);
  else if (lower.startsWith('http://')) rest = word.slice(7);
  else if (word.includes('://')) return null;
  else full = `https://${word}`;
  const cut = rest.search(/[/?#]/);
  // No host, or no meeting after it (a bare meet.google.com is not a call).
  if (cut <= 0 || rest[cut] !== '/' || rest.slice(cut).replace(/\/+$/, '') === '') return null;
  let host = rest.slice(0, cut).toLowerCase();
  if (host.includes('@')) return null;
  const port = host.lastIndexOf(':');
  if (port >= 0) host = host.slice(0, port);
  const found = SERVICES.find(([domain]) => host === domain || host.endsWith(`.${domain}`));
  return found ? { url: full, service: found[1] } : null;
}

/** The first address on a known service in the sources, read in order; null when there is none. */
export function videoLink(sources: VideoSources): VideoLink | null {
  for (const text of [sources.conference, sources.url, sources.location, sources.description]) {
    if (!text) continue;
    for (const word of text.split(BREAKS)) {
      const link = word ? check(word.replace(/[.,;:!?]+$/, '')) : null;
      if (link) return link;
    }
  }
  return null;
}

/** "Join the Zoom call" for a screen reader and a tooltip. */
export function joinLabel(link: VideoLink): string {
  return `Join the ${link.service} call`;
}

/** A new Jitsi room: an address on meet.jit.si with a random, unguessable name (128 random bits), so no account is needed and nobody finds it by guessing. */
export function newJitsiLink(): string {
  const slug = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('');
  return `https://meet.jit.si/harbour-${slug}`;
}

/** A pasted address as a video call: its https address on a known service, or null. */
export function pastedCall(text: string): VideoLink | null {
  return videoLink({ conference: text.trim() });
}

/** Whether a place only names a meeting service ("Teams", "Zoom", "Google Meet"): there is nowhere to find on a map, and the call's own link, when the event has one, is what to open (Join). */
export function isMeetingPlace(place: string): boolean {
  return /^(microsoft teams|ms teams|teams|zoom|google meet|meet|whereby|jitsi|webex|skype)( meeting| call)?$/i.test(place.trim());
}
