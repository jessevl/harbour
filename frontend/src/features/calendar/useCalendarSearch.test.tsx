/**
 * @file useCalendarSearch.test.tsx
 * @description The calendar opens `?date=2026-11-10&event=ev1`: it moves to the day once started, waits for that day's window, then selects the event (its instance on that day), opens the side panel and drops the search; an event it does not find leaves nothing selected but still drops the search.
 */
import { renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Instance, RangeAnswer } from '@/api/davTypes';
import { useCalendarStore } from '@/stores/calendarStore';
import { useNavigationStore } from '@/stores/navigationStore';
import { eventKeyOn, useCalendarSearch } from './useCalendarSearch';

const route = vi.hoisted(() => {
  const search: { date?: string; event?: string; view?: 'day' | 'week' | 'month' | 'lanes' | 'agenda' | 'year' } = {};
  return { search, navigate: vi.fn(), path: '/calendar' };
});
vi.mock('@tanstack/react-router', () => ({
  getRouteApi: () => ({ useSearch: () => route.search, useNavigate: () => route.navigate }),
  useRouter: () => ({ state: { location: { pathname: route.path } } }),
}));

function instance(key: string, object: string, start: string): Instance {
  return { key, object, collection: 'fam', recurrenceId: null, override: false, start, end: start, allDay: false, summary: 'x', for: [], car: false, lanes: [], status: 'confirmed', transp: 'opaque', level: 'everything', hue: 'blue', readOnly: false, reminders: [], source: null };
}

function answer(from: string, to: string, instances: Instance[]): RangeAnswer {
  return { tz: 'Europe/Amsterdam', from, to, version: 'v', collections: [], objects: [], instances, meals: [], birthdays: [], status: { events: 0, dinners: { days: 0, planned: 0 } } };
}

const goTo = vi.fn();
const select = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  route.search = {};
  useCalendarStore.setState({ anchor: '2026-11-04', answer: null, settled: true, goTo, select });
  useNavigationStore.setState({ sidePanelOpen: false });
});

describe('eventKeyOn', () => {
  it('picks the instance on the day asked for, else the first', () => {
    const list = [instance('ev1/a', 'ev1', '2026-11-03T15:00:00+01:00'), instance('ev1/b', 'ev1', '2026-11-10T15:00:00+01:00'), instance('x', 'other', '2026-11-10T09:00:00+01:00')];
    expect(eventKeyOn(list, 'ev1', '2026-11-10')).toBe('ev1/b');
    expect(eventKeyOn(list, 'ev1', '2026-12-01')).toBe('ev1/a');
    expect(eventKeyOn(list, 'gone', '2026-11-10')).toBeNull();
  });
});

/** The link is spent: `event` leaves the address; the day and the view stay. */
function expectSpent(): void {
  const spent = route.navigate.mock.calls.map((c) => c[0] as { search: (prev: object) => object; replace: boolean }).find((c) => (c.search({ event: 'x' }) as { event?: string }).event === undefined);
  expect(spent?.replace).toBe(true);
  expect(spent?.search({ date: '2026-11-10', event: 'ev1', view: 'agenda' })).toEqual({ date: '2026-11-10', event: undefined, view: 'agenda' });
}

describe('useCalendarSearch', () => {
  it('moves to the day, then selects the event and opens the panel once that window is loaded', () => {
    route.search = { date: '2026-11-10', event: 'ev1' };
    const { rerender } = renderHook(() => useCalendarSearch(true));
    expect(goTo).toHaveBeenCalledWith('2026-11-10');
    expect(select).not.toHaveBeenCalled();

    // The old week's answer does not count; the new one does.
    useCalendarStore.setState({ answer: answer('2026-11-02', '2026-11-09', []) });
    rerender();
    expect(select).not.toHaveBeenCalled();
    useCalendarStore.setState({ answer: answer('2026-11-09', '2026-11-16', [instance('ev1', 'ev1', '2026-11-10T15:00:00+01:00')]) });
    rerender();
    expect(select).toHaveBeenCalledWith('ev1');
    expect(useNavigationStore.getState().sidePanelOpen).toBe(true);
    expectSpent();
  });

  it('opens the view the address names', () => {
    route.search = { view: 'agenda' };
    const setView = vi.fn();
    useCalendarStore.setState({ setView });
    renderHook(() => useCalendarSearch(true));
    expect(setView).toHaveBeenCalledWith('agenda');
  });

  it('writes the day and the view to the address when the calendar moves (a new entry), and only completes a bare address in place', () => {
    useCalendarStore.setState({ anchor: '2026-11-10', view: 'week' });
    route.search = {};
    renderHook(() => useCalendarSearch(true));
    const first = route.navigate.mock.calls[0]?.[0] as { search: (prev: object) => object; replace: boolean };
    expect(first.replace).toBe(true);
    expect(first.search({})).toEqual({ date: '2026-11-10', view: 'week' });

    route.navigate.mockClear();
    route.search = { date: '2026-11-10', view: 'week' };
    useCalendarStore.setState({ anchor: '2026-11-17' });
    renderHook(() => useCalendarSearch(true));
    const next = route.navigate.mock.calls[0]?.[0] as { search: (prev: object) => object; replace: boolean };
    expect(next.replace).toBe(false);
    expect(next.search({ date: '2026-11-10', view: 'week' })).toEqual({ date: '2026-11-17', view: 'week' });
  });

  it('does not rewrite the address once the page is being left', () => {
    route.path = '/onboarding';
    useCalendarStore.setState({ anchor: '2026-11-10', view: 'week' });
    route.search = {};
    renderHook(() => useCalendarSearch(true));
    route.path = '/calendar';
    expect(route.navigate).not.toHaveBeenCalled();
  });

  it('puts the calendar back where the address is (a reload, the back button)', () => {
    route.search = { date: '2026-11-03', view: 'month' };
    const setView = vi.fn();
    useCalendarStore.setState({ anchor: '2026-11-17', view: 'week', setView });
    renderHook(() => useCalendarSearch(true));
    expect(setView).toHaveBeenCalledWith('month');
    expect(goTo).toHaveBeenCalledWith('2026-11-03');
  });

  it('does nothing before the store has started', () => {
    route.search = { date: '2026-11-10', event: 'ev1' };
    renderHook(() => useCalendarSearch(false));
    expect(goTo).not.toHaveBeenCalled();
  });

  it('waits for the server’s answer when a cached one lacks the event, then selects it', () => {
    route.search = { date: '2026-11-10', event: 'new' };
    useCalendarStore.setState({ anchor: '2026-11-10', settled: false, answer: answer('2026-11-09', '2026-11-16', []) });
    const { rerender } = renderHook(() => useCalendarSearch(true));
    expect(route.navigate.mock.calls.some((c) => ((c[0] as { search: (prev: object) => { event?: string } }).search({ event: 'x' })).event === undefined)).toBe(false);
    useCalendarStore.setState({ settled: true, answer: answer('2026-11-09', '2026-11-16', [instance('new', 'new', '2026-11-10T15:00:00+01:00')]) });
    rerender();
    expect(select).toHaveBeenCalledWith('new');
    expectSpent();
  });

  it('drops the search when the event is not there', () => {
    route.search = { date: '2026-11-10', event: 'gone' };
    useCalendarStore.setState({ anchor: '2026-11-10', answer: answer('2026-11-09', '2026-11-16', []) });
    renderHook(() => useCalendarSearch(true));
    expect(goTo).not.toHaveBeenCalled();
    expect(select).not.toHaveBeenCalled();
    expectSpent();
  });
});
