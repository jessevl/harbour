/**
 * @file usePhoneSticky.ts
 * @description A band that stays under the phone's header as the page scrolls (the mail list's chips, the calendar's period header): `PHONE_STICKY` makes it stick right under the header row (sticky offsets count the scroller's own top padding, hence the difference), and `usePhoneSticky` tells the shell how tall it is (`--phone-sticky` on the stage), so the header's one translucent material is drawn behind both once content scrolls under. Something that sticks under the band adds `var(--phone-sticky)` to its own offset; `usePhoneUnder` tells the shell its height too (`--phone-under`, the three days' day names and all-day row), so the same material runs behind it and its hairline sits at its foot. `STICKY_MATERIAL` is that material for sticky parts the shell does not draw behind (the desktop grid's day headers and Family band): the bar's translucent paper and its blur.
 * Used by: the shell, the thread list, the phone calendar and the time grid.
 */
import { useEffect, type RefObject } from 'react';

/** The band's classes: sticky right under the header row, above the content that passes beneath it. */
export const PHONE_STICKY = 'sticky top-[calc(var(--phone-bar)-var(--phone-top))] z-[15]';

/** The one material of floating chrome (Frameer's bar: translucent paper and the float blur), for sticky parts that draw their own. */
export const STICKY_MATERIAL = 'bg-[var(--bar)] [backdrop-filter:var(--float-blur)]';

/** Keeps `variable` on the stage at the summed height of `parts` while `on`. */
function useStageHeight(variable: string, parts: ReadonlyArray<RefObject<HTMLElement | null>>, on: boolean): void {
  const [first, second] = parts;
  useEffect(() => {
    const els = [first?.current, second?.current].filter((el): el is HTMLElement => !!el);
    const main = els[0]?.closest('main');
    if (!on || !els.length || !main || typeof ResizeObserver === 'undefined') return;
    const seen = new ResizeObserver(() => main.style.setProperty(variable, `${Math.ceil(els.reduce((sum, el) => sum + el.getBoundingClientRect().height, 0))}px`));
    els.forEach((el) => seen.observe(el));
    return () => {
      seen.disconnect();
      main.style.removeProperty(variable);
    };
  }, [variable, first, second, on]);
}

/** Keeps `--phone-sticky` on the stage at the band's height while `on`. */
export function usePhoneSticky(ref: RefObject<HTMLElement | null>, on: boolean): void {
  useStageHeight('--phone-sticky', [ref], on);
}

/** Keeps `--phone-under` on the stage at the height of what sticks under the band (one or two stacked parts) while `on`. */
export function usePhoneUnder(first: RefObject<HTMLElement | null>, second: RefObject<HTMLElement | null>, on: boolean): void {
  useStageHeight('--phone-under', [first, second], on);
}
