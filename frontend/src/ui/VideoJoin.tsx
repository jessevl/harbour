/**
 * @file VideoJoin.tsx
 * @description The **Join** of an event with a video call (lib/videoLink: Teams, Meet, Zoom, Whereby, Jitsi): a pill in the event panel ("Join · Zoom") and a small icon link on a block, an Agenda row and a phone day row. Both are plain links that open the call in a new tab; nothing is fetched. The icon stops its click from reaching the row around it, so joining does not also open the event.
 * Used by: the event panel, EventBlock, AgendaRows and PhoneCalendar's day list.
 */
import type { MouseEvent, PointerEvent } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { joinLabel, type VideoLink } from '@/lib/videoLink';

const FOCUS = 'outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

/** The panel's Join: the service's name beside it. */
export function JoinButton({ link }: { link: VideoLink }) {
  return (
    <a
      href={link.url}
      target="_blank"
      rel="noopener noreferrer"
      data-testid="video-join"
      aria-label={joinLabel(link)}
      className={`inline-flex h-8 w-fit items-center gap-1.5 rounded-full border border-[var(--line-2)] px-3 text-[13px] font-semibold text-[var(--ink)] hover:bg-[var(--hover)] ${FOCUS}`}
    >
      <LineIcon name="videocall" size={16} inherit />
      Join
      <span className="font-normal text-[var(--ink-2)]">· {link.service}</span>
    </a>
  );
}

const stop = (event: MouseEvent | PointerEvent) => event.stopPropagation();

/** The small icon of a block or a row; it takes the ink of what it sits on. */
export function JoinIcon({ link, size = 14, className = '' }: { link: VideoLink; size?: number; className?: string }) {
  return (
    <a
      href={link.url}
      target="_blank"
      rel="noopener noreferrer"
      draggable={false}
      data-testid="video-join-icon"
      aria-label={joinLabel(link)}
      title={joinLabel(link)}
      onClick={stop}
      onPointerDown={stop}
      className={`relative z-[1] inline-flex flex-shrink-0 items-center justify-center rounded-full ${FOCUS} ${className}`}
    >
      <LineIcon name="videocall" size={size} inherit />
    </a>
  );
}
