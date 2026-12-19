/**
 * @file EventLinks.tsx
 * @description The links of an event panel: the place as a plain link that opens it in OpenStreetMap in a new tab, and the web addresses of the notes, which a text box cannot make clickable. Nothing is fetched: the place goes to the map service only when the person follows the link.
 * Used by: the event panel.
 */
import { linksIn, mapLink } from '@/lib/links';
import { isMeetingPlace } from '@/lib/videoLink';

const LINK = 'min-w-0 truncate text-sm text-[var(--ink)] underline decoration-[var(--line-2)] underline-offset-2 outline-none hover:decoration-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

/** The place on a map. With `always` the place itself is the link (a read-only event); else a short "Open in maps" under the field. */
export function PlaceLink({ place, always = false }: { place: string; always?: boolean }) {
  const href = mapLink(place);
  if (!href) return null;
  // "Teams" is a meeting, not a place on a map: plain words (the Call row has Join when the event carries a link).
  if (isMeetingPlace(place)) return always ? <span data-testid="place-meeting" className="min-w-0 truncate text-sm text-[var(--ink)]">{place}</span> : null;
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" data-testid="place-link" aria-label={always ? `${place}, open in maps` : 'Open the place in maps'} className={LINK}>
      {always ? place : 'Open in maps'}
    </a>
  );
}

/** The web addresses in the notes, once each. */
export function NoteLinks({ notes }: { notes: string }) {
  const links = linksIn(notes);
  if (links.length === 0) return null;
  return (
    <ul aria-label="Links in the notes" className="flex min-w-0 flex-col gap-0.5">
      {links.map((href) => (
        <li key={href} className="flex min-w-0">
          <a href={href} target="_blank" rel="noopener noreferrer" className={LINK}>
            {href}
          </a>
        </li>
      ))}
    </ul>
  );
}
