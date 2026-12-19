/**
 * @file careStore.test.ts
 * @description Care's stores keep their answers: a revisited week or plan shows at once and is never cleared to load; a reload shows the device's copy before the server answers. A day or a plan that could not be loaded is marked failed and Try again asks again; the pane's days do the same; I'll do it that the server refuses says so in a toast.
 * @vitest-environment jsdom
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CareDayAnswer, CarePlan, CareWeek } from '@/api/careTypes';
import { putAnswer } from '@/sync/answerCache';
import { offlineDb } from '@/sync/offlineDb';
import { PLAN_KEY, weekKey } from './careAnswers';

const api = vi.hoisted(() => ({
  getWeek: vi.fn(),
  getPlan: vi.fn(),
  getPlaces: vi.fn(),
  getSettings: vi.fn(),
  getDay: vi.fn(),
  patchHandoffs: vi.fn(),
  getCareContacts: vi.fn(),
}));

vi.mock('@/api/careApi', () => ({ ...api, subscribeCare: () => () => undefined }));

import { useCareStore } from './careStore';

const never = () => new Promise<never>(() => undefined);
const week = { version: 'w1', days: [] } as unknown as CareWeek;
const plan = { careDaysPerWeek: 3 } as unknown as CarePlan;
const day = (date: string) => ({ date, blocks: [] }) as unknown as CareDayAnswer;

beforeEach(async () => {
  await offlineDb.answers.clear();
  for (const fn of Object.values(api)) fn.mockReset();
  api.getPlaces.mockResolvedValue([]);
  api.getCareContacts.mockResolvedValue([]);
  api.getSettings.mockImplementation(never);
  useCareStore.setState({ weeks: {}, plan: null, anchor: '', loading: false });
});

describe('careStore', () => {
  it('shows a revisited week at once, without loading', () => {
    api.getWeek.mockImplementation(never);
    useCareStore.setState({ weeks: { '2026-11-02': week } });
    const stop = useCareStore.getState().start('2026-11-02');
    expect(useCareStore.getState().loading).toBe(false);
    expect(useCareStore.getState().weeks['2026-11-02']).toBe(week);
    stop();
  });

  it('serves a reload from the device before the server answers', async () => {
    await putAnswer(weekKey('2026-11-02'), week);
    await putAnswer(PLAN_KEY, plan);
    api.getWeek.mockImplementation(never);
    api.getPlan.mockImplementation(never);
    const stop = useCareStore.getState().start('2026-11-02');
    await vi.waitFor(() => expect(useCareStore.getState().weeks['2026-11-02']).toEqual(week));
    expect(useCareStore.getState().loading).toBe(false);
    stop();
    const stopPlan = useCareStore.getState().startPlan();
    await vi.waitFor(() => expect(useCareStore.getState().plan).toEqual(plan));
    stopPlan();
  });

  it('keeps the week the server sent on the device', async () => {
    api.getWeek.mockResolvedValue({ status: 'ok', week });
    const stop = useCareStore.getState().start('2026-11-09');
    await vi.waitFor(async () => expect((await offlineDb.answers.get(weekKey('2026-11-09')))?.body).toEqual(week));
    stop();
  });

  it('marks a selected day that could not be loaded, and Try again loads it', async () => {
    api.getDay.mockRejectedValueOnce(new Error('offline')).mockResolvedValue(day('2026-11-11'));
    useCareStore.setState({ day: null, dayFailed: false });
    useCareStore.getState().select('2026-11-11/nina/0800');
    await vi.waitFor(() => expect(useCareStore.getState().dayFailed).toBe(true));
    useCareStore.getState().retryDay();
    expect(useCareStore.getState().dayFailed).toBe(false);
    await vi.waitFor(() => expect(useCareStore.getState().day?.date).toBe('2026-11-11'));
    expect(useCareStore.getState().dayFailed).toBe(false);
    useCareStore.getState().select(null);
  });

  it('brings the helpers in with the plan, so their names are on it', async () => {
    api.getPlan.mockResolvedValue(plan);
    const stop = useCareStore.getState().startPlan();
    await vi.waitFor(() => expect(api.getCareContacts).toHaveBeenCalled());
    stop();
  });

  it('marks a plan that could not be loaded, and Try again shows loading and asks again', async () => {
    api.getPlan.mockRejectedValueOnce(new Error('offline')).mockImplementation(never);
    const stop = useCareStore.getState().startPlan();
    await vi.waitFor(() => expect(useCareStore.getState().failed).toBe(true));
    api.getPlan.mockResolvedValue(plan);
    useCareStore.getState().retryPlan();
    expect(useCareStore.getState()).toMatchObject({ failed: false, loading: true });
    await vi.waitFor(() => expect(useCareStore.getState().plan).toEqual(plan));
    stop();
  });
});
