/**
 * @file useHome.ts
 * @description Keeps the family home page's answer fresh: loads `GET /api/home` for a day (conditionally, with the version as `If-None-Match`), asks again when the care topic, a calendar topic or the dinners speak (settled for a moment so several messages cost one request), and every 5 minutes as a safety net. A failed refresh keeps what is on screen; only a first load that fails is reported.
 * Used by: HomePage.
 */
import { useEffect, useState } from 'react';
import { getCollections, responseStatus, subscribeMeals } from '@/api/calendarApi';
import { subscribeTopics } from '@/api/familyApi';
import { getHome, type HomeAnswer } from '@/api/homeApi';

const SETTLE_MS = 250;
const REFRESH_MS = 5 * 60_000;

export interface HomeState {
  answer: HomeAnswer | null;
  /** True while nothing is held and the first load has not finished. */
  loading: boolean;
  /** The status of the failed first load (0 for a network failure); null when nothing failed. */
  failed: number | null;
}

interface Held {
  date: string;
  answer: HomeAnswer | null;
  failed: number | null;
}

export function useHome(date: string): HomeState {
  // Keyed by day, so another day starts empty without resetting state inside the effect.
  const [state, setState] = useState<Held>({ date, answer: null, failed: null });

  useEffect(() => {
    let live = true;
    let held: HomeAnswer | null = null;

    const load = async () => {
      try {
        const result = await getHome(date, held?.version);
        if (!live) return;
        if (result.status === 'ok') {
          held = result.answer;
          setState({ date, answer: result.answer, failed: null });
        }
      } catch (error) {
        if (live && held === null) setState({ date, answer: null, failed: responseStatus(error) ?? 0 });
      }
    };

    let timer: ReturnType<typeof setTimeout> | null = null;
    const again = () => {
      if (timer) clearTimeout(timer);
      timer = setTimeout(() => void load(), SETTLE_MS);
    };

    void load();
    const interval = setInterval(() => void load(), REFRESH_MS);
    const stopMeals = subscribeMeals(again);
    let stopTopics: () => void = () => undefined;
    void getCollections()
      .then((collections) => {
        if (live) stopTopics = subscribeTopics(['care', ...collections.map((c) => `calendar/${c.id}`)], again);
      })
      .catch(() => undefined);

    return () => {
      live = false;
      if (timer) clearTimeout(timer);
      clearInterval(interval);
      stopMeals();
      stopTopics();
    };
  }, [date]);

  if (state.date !== date) return { answer: null, loading: true, failed: null };
  return { answer: state.answer, loading: state.answer === null && state.failed === null, failed: state.failed };
}
