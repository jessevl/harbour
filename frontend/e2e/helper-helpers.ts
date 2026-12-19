/**
 * @file helper-helpers.ts
 * @description A step the helper specs share: putting the seed's Wednesday 16:45 pick-up back (nobody holds it, nobody is asked).
 */
import type { APIRequestContext } from '@playwright/test';
import { get } from './care-helpers';
import { TEST_USER, tokenFor } from './test-config';

interface DayHandoff {
  legs: string[];
  time: string;
  state: string;
}

/** Wednesday's 16:45 pick-up and its asks back to the seed: nobody holds it, nobody is asked. */
export async function clearPickUp(request: APIRequestContext): Promise<void> {
  const headers = { Authorization: await tokenFor(request, TEST_USER) };
  const asks = await get<Array<{ id: string; kind: string }>>(request, '/api/care/asks?state=asked');
  for (const ask of asks.filter((a) => a.kind === 'handoff')) await request.delete(`/api/care/asks/${ask.id}`, { headers });
  const day = await get<{ handoffs: DayHandoff[] }>(request, '/api/care/day?date=2026-11-11');
  const open = day.handoffs.find((h) => h.time === '16:45');
  if (open) await request.patch('/api/care/handoffs', { headers, data: { legs: open.legs, by: null } });
}
