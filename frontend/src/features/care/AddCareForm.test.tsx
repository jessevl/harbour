/**
 * @file AddCareForm.test.tsx
 * @description Add care and editing care with the API stood in for. Adding sends `drop.minutes` and `pick.minutes` (15 unless changed). Editing Nina's daycare from Monday to Thursday to Monday to Wednesday from a date: the form opens filled in, the preview is asked before saving, and saving replaces the series from that date in one request (`PUT /series/{series}`), so the past stays; the preview leaves the old series out. Care at home has no handoffs.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CarePlace, PlanRule, PreviewAnswer } from '@/api/careTypes';
import type { Person } from '@/api/types';

const preview: PreviewAnswer = { week: '2031-01-05', blocks: [], taken: [], halvesPerWeek: 6, minutesPerWeek: 0, clashes: [], asks: [] };
const api = vi.hoisted(() => ({
  getPlan: vi.fn(async () => ({ usual: { A: {}, B: {} }, weeks: 'every', careDaysPerWeek: 0, helperDays: [], nextAway: null, places: [] })),
  getSettings: vi.fn(async () => ({ day: { start: '08:00', midday: '12:30', end: '18:00', weekdays: [1, 2, 3, 4, 5] }, children: [], termCalendar: '' })),
  previewRules: vi.fn(),
  saveRules: vi.fn(async () => ({ asks: [] })),
  patchRule: vi.fn(async () => undefined),
  replaceSeries: vi.fn(async () => ({ asks: [] })),
  deleteRule: vi.fn(async () => undefined),
}));
vi.mock('@/api/careApi', async (original) => ({ ...(await original<object>()), ...api }));
vi.mock('@frameer/shell/useShellMode', () => ({ useIsMobile: () => false }));

import { registerHarbourIcons } from '@/icons/harbourIcons';
import { groupSeries } from '@/lib/careSeries';
import { useAuthStore } from '@/stores/authStore';
import { useCareStore } from '@/stores/careStore';
import { useStageStore } from '@frameer/shell/parts';
import { useHouseholdStore } from '@/stores/householdStore';
import { pickDay } from '@/test/pickers';
import { AddCareForm } from './AddCareForm';

const person = (id: string, name: string, role: Person['role'], birthDate = ''): Person => ({ id, name, initial: name.charAt(0), hue: 'blue', role, admin: role === 'adult', email: '', hasSignIn: false, birthDate, schoolGroup: '' });
const berkhof = { id: 'berkhof', name: 'De Berkhof', kind: 'day', children: ['nina'], hours: [{ weekdays: [1, 2, 3, 4], from: '08:00', to: '18:00' }] } as unknown as CarePlace;
const rule = (weekday: number): PlanRule => ({
  id: `r${weekday}`, series: 's1', child: 'nina', weekday, kind: 'day', place: 'berkhof', halves: ['am', 'pm'], from: '08:00', to: '18:00', weeks: 'every', start: '2020-09-01', end: null, termOnly: true,
  drop: { time: '07:55', by: 'mila', minutes: 10 }, pick: { time: '18:00', by: 'mila' }, follows: false, draft: false,
});

beforeEach(() => {
  vi.clearAllMocks();
  api.previewRules.mockResolvedValue(preview);
  registerHarbourIcons();
  useHouseholdStore.setState({ household: { id: 'h', name: 'H', timeZone: 'Europe/Amsterdam', people: [person('mila', 'Mila', 'adult'), person('nina', 'Nina', 'kid', '2019-01-01')] } });
  useAuthStore.setState({ me: { id: 'mila' } as never });
  useCareStore.setState({ places: [berkhof] });
});

describe('Add care', () => {
  it('sends how long the drop-off and the pick-up take, 15 minutes unless changed', async () => {
    render(<AddCareForm seed={{ child: 'nina', place: 'berkhof', start: '2031-01-05' }} onClose={() => undefined} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Monday morning' }));
    fireEvent.change(await screen.findByLabelText('Monday pick-up minutes'), { target: { value: '30' } });
    await waitFor(() => expect(api.previewRules).toHaveBeenCalled(), { timeout: 5000 });
    await waitFor(() => expect(screen.getByRole('button', { name: /Add to Nina/ })).toBeEnabled(), { timeout: 5000 });
    fireEvent.click(screen.getByRole('button', { name: /Add to Nina/ }));
    await waitFor(() => expect(api.saveRules).toHaveBeenCalled(), { timeout: 5000 });
    const [[rules, draft]] = api.saveRules.mock.calls as unknown as [[{ drop: unknown; pick: unknown }[], boolean]];
    expect(draft).toBe(false);
    expect(rules[0]?.drop).toMatchObject({ minutes: 15 });
    expect(rules[0]?.pick).toMatchObject({ minutes: 30 });
  });
});

describe('Edit care', () => {
  it('moves Nina’s daycare from Mon to Thu to Mon to Wed from a date, after the preview', async () => {
    const [series] = groupSeries([1, 2, 3, 4].map(rule), []);
    render(<AddCareForm seed={{ edit: series }} onClose={() => undefined} />);
    expect(await screen.findByText('Edit care')).toBeInTheDocument();
    // Filled in: the length of Monday's drop-off comes from the rule.
    expect(screen.getByLabelText('Monday drop-off minutes')).toHaveValue(10);
    expect(screen.getByLabelText('Monday pick-up minutes')).toHaveValue(15);
    expect(screen.queryByRole('radio', { name: 'Just once' })).toBeNull();
    pickDay('Change from', '2031-01-05');
    fireEvent.click(screen.getByRole('button', { name: 'Thursday morning' }));
    fireEvent.click(screen.getByRole('button', { name: 'Thursday afternoon' }));
    await waitFor(() => expect(api.previewRules).toHaveBeenCalled(), { timeout: 5000 });
    await waitFor(() => expect(screen.getByText('No clashes')).toBeInTheDocument(), { timeout: 5000 });
    await waitFor(() => expect(screen.getByRole('button', { name: 'Save changes' })).toBeEnabled(), { timeout: 5000 });
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }));
    // One request replaces the series from the date; nothing is patched or deleted rule by rule.
    await waitFor(() => expect(api.replaceSeries).toHaveBeenCalledTimes(1), { timeout: 5000 });
    const [id, fromDate, rules] = api.replaceSeries.mock.calls[0] as unknown as [string, string, { weekday: number; drop: unknown; pick: unknown }[]];
    expect([id, fromDate, rules.map((r) => r.weekday)]).toEqual(['s1', '2031-01-05', [1, 2, 3]]);
    expect(rules[0]).toMatchObject({ drop: { time: '07:55', by: 'mila', minutes: 10 }, pick: { time: '18:00', by: 'mila', minutes: 15 } });
    expect(api.patchRule).not.toHaveBeenCalled();
    expect(api.deleteRule).not.toHaveBeenCalled();
    expect(api.saveRules).not.toHaveBeenCalled();
    expect(await screen.findByTestId('add-care-done')).toHaveTextContent('Changed Nina’s plan from');
  });

  it('previews the result of the change, leaving the old series out', async () => {
    const [series] = groupSeries([1, 2, 3, 4].map(rule), []);
    render(<AddCareForm seed={{ edit: series }} onClose={() => undefined} />);
    await screen.findByRole('button', { name: /^Change from/ });
    pickDay('Change from', '2031-01-05');
    await waitFor(() => expect(api.previewRules).toHaveBeenCalledWith(expect.anything(), { series: 's1', fromDate: '2031-01-05' }), { timeout: 5000 });
    await waitFor(() => expect(screen.getByText('No clashes')).toBeInTheDocument(), { timeout: 5000 });
  });
});

describe('Add care at home', () => {
  it('shows no handoffs for care with a parent at home and sends none', async () => {
    render(<AddCareForm seed={{ child: 'nina', start: '2031-01-05' }} onClose={() => undefined} />);
    fireEvent.click(await screen.findByRole('radio', { name: /Home/ }));
    expect(screen.queryByText('Handoffs, unless the week says otherwise')).toBeNull();
    fireEvent.click(await screen.findByRole('button', { name: 'Monday afternoon' }));
    await waitFor(() => expect(api.previewRules).toHaveBeenCalled(), { timeout: 5000 });
    const [rules] = api.previewRules.mock.calls.at(-1) as unknown as [{ kind: string; drop: unknown; pick: unknown }[]];
    expect(rules[0]).toMatchObject({ kind: 'home', drop: null, pick: null });
  });
});

describe('Add care in the side panel', () => {
  it('stacks the preview under the fields in the 480 px panel and keeps two columns in a dialog', async () => {
    useStageStore.setState({ panelTarget: document.body.appendChild(document.createElement('div')) });
    const { unmount } = render(<AddCareForm seed={{ child: 'nina', start: '2031-01-05' }} onClose={() => undefined} host="panel" />);
    const fields = (await screen.findByLabelText('Preview')).parentElement;
    expect(fields).toHaveClass('flex-col');
    expect(fields?.className).not.toContain('grid-cols');
    unmount();
    render(<AddCareForm seed={{ child: 'nina', start: '2031-01-05' }} onClose={() => undefined} />);
    expect((await screen.findByLabelText('Preview')).parentElement?.className).toContain('grid-cols');
  });
});
