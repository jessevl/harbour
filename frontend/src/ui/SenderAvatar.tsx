/**
 * @file SenderAvatar.tsx
 * @description A mail sender's avatar: their coloured initial (PersonAvatar, the hue the server gave every sender), and over it, once it has loaded, the picture on their Family-book card or their organisation's logo (Sender logos, a device choice). The picture fills the round avatar on a white backing with a hairline ring, so a logo with transparent or white edges still reads as a disc, contained with a little padding. It is fetched when the avatar comes near the screen, once per session per card or domain (stores/senderPictures), and shown only after it has loaded: until then, and when there is none or it fails, the initial stays, so there is no broken image and nothing shifts.
 * `data-avatar` lets the visual specs paint it in the neutral avatar fill (e2e/visual-mask.css).
 * Used by: the thread rows, the thread view's message heads and the thread header.
 */
import { useEffect, useMemo, useRef, useState } from 'react';
import type { Participant } from '@/api/mailTypes';
import { displayName } from '@/lib/mailSelect';
import { senderPicture } from '@/lib/senderPicture';
import { useMailPrefs } from '@/stores/mailPrefsStore';
import { knownSenderPicture, senderPictureUrl } from '@/stores/senderPictures';
import { PersonAvatar } from './PersonAvatar';

/** How far outside the screen an avatar starts fetching its picture. */
const NEAR = '200px';

export function SenderAvatar({ person, size = 32, initial, label }: { person: Participant; size?: number; initial?: string; label?: string }) {
  const logos = useMailPrefs((s) => s.senderLogos);
  const { org, photo } = person;
  const picture = useMemo(() => senderPicture({ org, photo }, logos), [org, photo, logos]);
  // The picture fetched for a key; one already known this session is read at once, so a row drawn again shows it without a frame of initial.
  const [found, setFound] = useState<{ key: string; url: string | null }>({ key: '', url: null });
  // A URL whose image failed to draw: the initial stays.
  const [failed, setFailed] = useState<string | null>(null);
  // The URL whose image has loaded: the picture shows only then, so a slow or broken one never flashes.
  const [loaded, setLoaded] = useState<string | null>(null);
  const fetched = !picture ? null : found.key === picture.key ? found.url : (knownSenderPicture(picture) ?? null);
  const url = fetched !== null && fetched !== failed ? fetched : null;
  const shown = url !== null && loaded === url;
  const box = useRef<HTMLSpanElement>(null);

  useEffect(() => {
    if (!picture || knownSenderPicture(picture) !== undefined) return;
    let live = true;
    const load = () => void senderPictureUrl(picture).then((u) => live && setFound({ key: picture.key, url: u }));
    const el = box.current;
    if (!el || typeof IntersectionObserver === 'undefined') {
      load();
      return () => {
        live = false;
      };
    }
    const seen = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          seen.disconnect();
          load();
        }
      },
      { rootMargin: NEAR },
    );
    seen.observe(el);
    return () => {
      live = false;
      seen.disconnect();
    };
  }, [picture]);

  return (
    <span ref={box} className="relative inline-flex flex-shrink-0 rounded-full" style={{ width: size, height: size }}>
      <PersonAvatar initial={initial ?? (displayName(person).charAt(0).toUpperCase() || '?')} hue={person.hue ?? 'gray'} size={size} {...(label ? { label } : {})} />
      {url ? (
        <span aria-hidden="true" data-avatar="" data-testid="sender-picture" data-shown={shown ? 'true' : 'false'} className={`pointer-events-none absolute inset-0 overflow-hidden rounded-full bg-white ${shown ? 'opacity-100' : 'opacity-0'}`}>
          <img
            key={url}
            src={url}
            alt=""
            draggable={false}
            decoding="async"
            onLoad={() => setLoaded(url)}
            onError={() => setFailed(url)}
            className={`h-full w-full ${picture?.kind === 'photo' ? 'object-cover' : 'object-contain'}`}
            style={picture?.kind === 'photo' ? undefined : { padding: Math.max(2, Math.round(size * 0.12)) }}
          />
          <span className="absolute inset-0 rounded-full" style={{ boxShadow: 'inset 0 0 0 1px var(--line-2)' }} />
        </span>
      ) : null}
    </span>
  );
}
