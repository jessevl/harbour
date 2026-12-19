/**
 * @file careAnswers.ts
 * @description The device's copy of Care's last answers (weeks by their first day, the plan, days by date): a thin layer over the answer cache, which is a lazy chunk so the entry chunk stays small. A screen reads it before the network and keeps every new answer; the sign-out clears the whole cache. Never throws: a device without storage starts from the network.
 * Used by: careStore.
 */
const cache = () => import('@/sync/answerCache');

export const weekKey = (monday: string): string => `care:week:${monday}`;
export const dayKey = (date: string): string => `care:day:${date}`;
export const PLAN_KEY = 'care:plan';

/** The kept answer under `key`, or undefined. */
export async function keptCare<T>(key: string): Promise<T | undefined> {
  try {
    return (await (await cache()).getAnswer<T>(key))?.body;
  } catch {
    return undefined;
  }
}

/** Keeps `body` under `key`, replacing the older answer. */
export function keepCare(key: string, body: unknown): void {
  void cache()
    .then((c) => c.putAnswer(key, body))
    .catch(() => undefined);
}
