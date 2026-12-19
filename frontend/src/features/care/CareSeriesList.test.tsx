/**
 * @file CareSeriesList.test.tsx
 * @description Care in the plan per series: an adult sees Edit and Remove and a kid sees none; Edit opens Add care on the series; Remove from a date sends DELETE with `from` and the plan is asked again; a draft is removed whole, without a date.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CarePlace, CarePlan, PlanRule } from '@/api/careTypes';
import type { Person } from '@/api/types';

const api = vi.hoisted(() => ({ countChangedOnStop: vi.fn(async () => 2), deleteSeries: vi.fn(async () => undefined), getPlan: vi.fn(async () => ({})), getPlaces: vi.fn(async () => []) }));
vi.mock('@/api/careApi', async (original) => ({ ...(await original<object>()), ...api }));

import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useCareFormStore } from '@/stores/careFormStore';
import { peopleById } from '@/ui/care/careWords';
import { pickDay } from '@/test/pickers';
import { CareSeriesList } from './CareSeriesList';

const kid = (id: string, name: string): Person => ({ id, name, initial: name.charAt(0), hue: 'blue', role: 'kid', admin: false, email: '', hasSignIn: false, birthDate: '', schoolGroup: '' });
const people = peopleById([kid('nina', 'Nina'), kid('tim', 'Tim')]);
const places = [{ id: 'berkhof', name: 'De Berkhof' }, { id: 'bso', name: 'BSO Zeepaard' }] as CarePlace[];
const rule = (id: string, weekday: number, extra: Partial<PlanRule>): PlanRule => ({
  id, series: 's-' + (extra.child ?? 'nina'), child: 'nina', weekday, kind: 'day', place: 'berkhof', halves: ['am', 'pm'], from: '08:00', to: '18:00', weeks: 'every', start: '2020-09-01', end: null, termOnly: true, drop: null, pick: null, follows: false, draft: false, ...extra,
});
const plan = {
  rules: [rule('a', 1, {}), rule('b', 2, {}), rule('c', 3, { child: 'tim', kind: 'bso', place: 'bso', halves: ['pm'], series: 's-tim' })],
  drafts: [rule('d', 4, { child: 'tim', series: 's-draft', draft: true, start: '2099-01-01' })],
} as unknown as CarePlan;

beforeEach(() => {
  vi.clearAllMocks();
  registerHarbourIcons();
});

describe('the care series list', () => {
  it('lists each series with its place, days and start, drafts included', () => {
    render(<CareSeriesList plan={plan} places={places} people={people} canEdit today="2026-11-04" />);
    expect(screen.getByText('Nina · De Berkhof · Mon, Tue, full days · from 1 Sep')).toBeInTheDocument();
    expect(screen.getByText('Tim · BSO Zeepaard · Wed, afternoons · from 1 Sep')).toBeInTheDocument();
    expect(screen.getByText(/Tim · De Berkhof · Thu, full days · from 1 Jan · draft/)).toBeInTheDocument();
  });

  it('shows a kid no Edit or Remove', () => {
    render(<CareSeriesList plan={plan} places={places} people={people} canEdit={false} today="2026-11-04" />);
    expect(screen.getByTestId('care-series')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Edit|Remove/ })).toBeNull();
  });

  it('opens Add care on the series for Edit', () => {
    render(<CareSeriesList plan={plan} places={places} people={people} canEdit today="2026-11-04" />);
    fireEvent.click(screen.getByRole('button', { name: /^Edit Nina/ }));
    const form = useCareFormStore.getState().form;
    expect(form?.kind === 'add' ? form.seed.edit?.series : null).toBe('s-nina');
  });

  it('stops Tim’s after-school care from a date and asks the plan again', async () => {
    render(<CareSeriesList plan={plan} places={places} people={people} canEdit today="2026-11-04" />);
    fireEvent.click(screen.getByRole('button', { name: /^Remove Tim · BSO/ }));
    pickDay('Stop from', '2026-12-01');
    fireEvent.click(screen.getByRole('button', { name: 'Stop the care' }));
    await waitFor(() => expect(api.deleteSeries).toHaveBeenCalledWith('s-tim', '2026-12-01'));
    await waitFor(() => expect(api.getPlan).toHaveBeenCalled());
  });

  it('says how many changed pick-ups go with the care before it is confirmed', async () => {
    render(<CareSeriesList plan={plan} places={places} people={people} canEdit today="2026-11-04" />);
    fireEvent.click(screen.getByRole('button', { name: /^Remove Tim · BSO/ }));
    expect(await screen.findByText(/2 changed drop-offs and pick-ups go too/)).toBeInTheDocument();
    expect(api.countChangedOnStop).toHaveBeenCalledWith('s-tim', '2026-11-04');
  });

  it('removes a draft whole, without a date', async () => {
    render(<CareSeriesList plan={plan} places={places} people={people} canEdit today="2026-11-04" />);
    fireEvent.click(screen.getByRole('button', { name: /^Remove Tim · De Berkhof/ }));
    expect(screen.queryByLabelText('Stop from')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(api.deleteSeries).toHaveBeenCalledWith('s-draft', ''));
  });
});
