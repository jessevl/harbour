/**
 * @file usePaletteSearch.ts
 * @description What the palette shows for a typed query. Actions are answered at once ("Finish setting up" among them while the person's onboarding is not done). So are contacts, events and mail from what the device holds (paletteIndex: the cards, the instances of the cached calendar windows, the thread rows of the cached mail lists), read at idle before the palette is first opened, and again at each open and searched in memory on each key, so the open does no heavy work and nothing waits on the network. Mail (the index, `GET /api/mail/search`) and events (`GET /api/calendar/search`, upcoming) are then asked once the typing pauses for 150 ms and the query holds two letters, and their answers are added under what the device found (nothing shown moves); an answer for an older query is dropped, and one source failing leaves the others. Both endpoints apply visibility, so the palette shows only what the person may see.
 * Used by: CommandPalette.
 */
import { useEffect, useMemo, useState } from 'react';
import { searchEvents } from '@/api/calendarSearchApi';
import { searchMail } from '@/api/mailApi';
import { nowIn } from '@/lib/calendarDates';
import { eventRows, mailRows, searchActions, searchPrefix, searchPeople, wantsRemote, type PaletteRow } from '@/lib/paletteSearch';
import { localEventRows, localMailRows, mergeGroup } from '@/lib/paletteLocal';
import { NO_FILTERS, parseSearchInput } from '@/lib/mailSearchQuery';
import { shortcuts } from '@/lib/shortcuts';
import { whenIdle } from '@/lib/whenIdle';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';
import { offersFinishing, useOnboardingProgress } from '@/stores/onboardingStore';
import { heldNow, readHeld, refreshCards, watchHeld } from './paletteIndex';

/** How long the typing has to pause before the server is asked. */
export const PAUSE_MS = 150;

interface Remote {
  query: string;
  mail: PaletteRow[];
  events: PaletteRow[];
}

export function usePaletteSearch(query: string): { rows: PaletteRow[]; searching: boolean } {
  const [held, setHeld] = useState(heldNow);
  const [remote, setRemote] = useState<Remote>({ query: '', mail: [], events: [] });
  const tz = useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');
  // `search: koos` asks for mail only; the words after the prefix are what the sources are asked for.
  const trimmed = searchPrefix(query) ?? query.trim();
  const [keys] = useState(() => new Set(shortcuts.active()));
  const me = useMePerson();
  const finishSetup = offersFinishing(useOnboardingProgress(me?.id ?? ''), me?.role);

  // What the device holds is already in memory when the idle preloader has been (the first open does no reading). A moment after the palette is drawn it is read again, in case it changed, and the address book is brought up to date (at most every five minutes, and not in the opening frame: the first fetch writes every card to IndexedDB).
  useEffect(() => {
    const off = watchHeld(setHeld);
    const cancel = whenIdle(() => void readHeld(), 600);
    const later = window.setTimeout(refreshCards, 800);
    return () => {
      off();
      cancel();
      window.clearTimeout(later);
    };
  }, []);

  useEffect(() => {
    if (!wantsRemote(trimmed)) return;
    let current = true;
    const timer = window.setTimeout(() => {
      const { q, ...typed } = parseSearchInput(trimmed);
      const done = (patch: Partial<Remote>) => current && setRemote((r) => ({ ...(r.query === trimmed ? r : { query: trimmed, mail: [], events: [] }), ...patch }));
      searchMail(q, { ...NO_FILTERS, ...typed }).then(
        (answer) => done({ mail: mailRows(answer.hits, q) }),
        () => done({}),
      );
      searchEvents({ q: trimmed, when: 'upcoming', limit: 5 }).then(
        (answer) => done({ events: eventRows(answer.hits) }),
        () => done({}),
      );
    }, PAUSE_MS);
    return () => {
      current = false;
      window.clearTimeout(timer);
    };
  }, [trimmed]);

  const fresh = remote.query === trimmed && wantsRemote(trimmed);
  const rows = useMemo(() => {
    if (!trimmed) return searchActions(query, finishSetup, keys);
    const typed = parseSearchInput(trimmed);
    const asking = wantsRemote(trimmed);
    // A `from:` or `has:` in the query is the index's to answer; the device matches plain words.
    const plainMail = asking && typed.q !== '' && typed.from === '' && !typed.has;
    const mail = mergeGroup(plainMail ? localMailRows(held.threads, typed.q) : [], fresh ? remote.mail : []);
    const events = mergeGroup(asking ? localEventRows(held.instances, trimmed, nowIn(tz).date) : [], fresh ? remote.events : []);
    return [...searchActions(query, finishSetup, keys), ...mail, ...events, ...searchPeople(held.cards, trimmed)];
  }, [query, trimmed, fresh, remote, held, tz, finishSetup, keys]);
  return { rows, searching: wantsRemote(trimmed) && !fresh };
}
