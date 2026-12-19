/**
 * @file ContextBand.tsx
 * @description A context band: something to plan around that nobody acts on, drawn as a muted, evenly tinted band (no coloured edge: the suite has no one-sided borders) instead of an event ("Oma away", "Mila 09:00–10:30 · Busy"). It is never an event to open, drag or resize; a band whose subject has a panel of its own (a care day) takes `onOpen` and is then a button, otherwise it is plain text. The colour is a care kind's or gray, always muted.
 * Used by: the all-day row and the Lanes view (context instances and the helpers who are away).
 */
import type { Hue } from '@/api/types';
import { hueVar } from '@/lib/hue';

export interface BandItem {
  key: string;
  /** The whole band in words. */
  label: string;
  /** A care kind's hue; gray when left out. */
  hue?: Hue;
  /** Opens what the band is about (not an event). Without it the band is not interactive. */
  onOpen?: () => void;
}

const BAND = 'block w-full min-w-0 truncate rounded-md px-2 py-[3px] text-left text-[11.5px] leading-4 text-[var(--ink)]';

export function ContextBand({ band, className = '' }: { band: BandItem; className?: string }) {
  const hue = band.hue ?? 'gray';
  const style = { background: hueVar(hue, 'mark') };
  if (band.onOpen) {
    return (
      <button type="button" onClick={band.onOpen} title={band.label} data-testid="context-band" data-band={band.key} className={`${BAND} outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${className}`} style={style}>
        {band.label}
      </button>
    );
  }
  return (
    <div data-testid="context-band" data-band={band.key} title={band.label} className={`${BAND} ${className}`} style={style}>
      {band.label}
    </div>
  );
}
