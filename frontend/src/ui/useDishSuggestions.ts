/**
 * @file useDishSuggestions.ts
 * @description The dishes Plan dinner suggests: what the household made before that starts, in any word, with what is typed, asked 200 ms after typing stops and no more than 8 at a time, most often made first. An answer that arrives after the text changed again is dropped, and a failed request (offline, fixtures) suggests nothing: the field still takes any dish.
 * Used by: the meal editor.
 */
import { useEffect, useState } from 'react';
import { getDishes } from '@/api/familyApi';
import type { Dish } from '@/api/familyTypes';

/** How long typing waits before the meal editor asks for dishes. */
const SUGGEST_DEBOUNCE_MS = 200;

const LIMIT = 8;

export function useDishSuggestions(text: string, enabled = true): Dish[] {
  const [found, setFound] = useState<{ q: string; dishes: Dish[] }>({ q: '', dishes: [] });
  const q = text.trim();

  useEffect(() => {
    if (!enabled) return;
    let live = true;
    const timer = setTimeout(() => {
      void getDishes(q, LIMIT)
        .then((dishes) => live && setFound({ q, dishes }))
        .catch(() => live && setFound({ q, dishes: [] }));
    }, SUGGEST_DEBOUNCE_MS);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [q, enabled]);

  // The text typed since the answer left is not yet answered: show nothing rather than dishes for other letters.
  return enabled && found.q === q ? found.dishes : [];
}
