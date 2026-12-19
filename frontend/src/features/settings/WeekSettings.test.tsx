/**
 * @file WeekSettings.test.tsx
 * @description Settings › Week and holidays: an adult changes the first day of the week, the public holidays, the school terms and dinner time, and each saves at once with only what changed (a built-in school holidays list says up to when its dates go); a refused setting shows the form's own sentence, never the server's text; a failed load offers Try again; a kid is told the page is for adults. The server is stood in for.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { ClientResponseError } from 'pocketbase';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Person } from '@/api/types';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { typeTime } from '@/test/pickers';
import { WeekSettings } from './WeekSettings';

const api = vi.hoisted(() => ({ getFamilySettings: vi.fn(), patchFamilySettings: vi.fn() }));
vi.mock('@/api/familyApi', () => api);

const person = (id: string, role: Person['role']): Person => ({ id, name: id, initial: id.charAt(0), hue: 'blue', role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const settings = {
  termCalendar: '',
  dinnerTime: '18:00',
  weekStart: 'monday',
  calendars: [
    { id: 'c1', name: 'School holidays' },
    { id: 'c2', name: 'Family' },
    { id: 'builtin:school-nl-midden', name: 'School holidays · Netherlands, region midden', builtin: true, until: '2030-08-25' },
  ],
  country: 'NL',
  countries: [{ code: 'BE', name: 'Belgium' }, { code: 'DE', name: 'Germany' }, { code: 'NL', name: 'Netherlands' }],
  version: 'v1',
};

function signInAs(id: string, role: Person['role']) {
  useAuthStore.setState({ phase: 'ready', me: { id, email: '', name: id, initial: id.charAt(0) } });
  useHouseholdStore.setState({ household: { id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [person(id, role)] } as never });
}

function refusal(field: string, words: string) {
  return new ClientResponseError({ url: '/api/family/settings', status: 400, response: { status: 400, message: `${field}: ${words}`, data: { fields: { [field]: words } } } });
}

beforeEach(() => {
  api.getFamilySettings.mockReset().mockResolvedValue(settings);
  api.patchFamilySettings.mockReset();
});

describe('Week and holidays', () => {
  it('shows each setting’s value on its row', async () => {
    signInAs('mila', 'adult');
    render(<WeekSettings />);
    expect(await screen.findByRole('radio', { name: 'Mon' })).toHaveAttribute('aria-checked', 'true');
    expect(screen.getByRole('button', { name: /Public holidays/ })).toHaveTextContent('Netherlands');
    expect(screen.getByRole('button', { name: /School terms/ })).toHaveTextContent('None');
    expect(screen.queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
  });

  it('saves a changed dinner time at once, and only that', async () => {
    signInAs('mila', 'adult');
    api.patchFamilySettings.mockResolvedValue({ ...settings, dinnerTime: '18:30', version: 'v2' });
    render(<WeekSettings />);
    await screen.findByLabelText('Dinner time');
    typeTime('Dinner time', '18:30');
    await waitFor(() => expect(api.patchFamilySettings).toHaveBeenCalledWith({ dinnerTime: '18:30' }));
  });

  it('saves Sunday as the first day of the week', async () => {
    signInAs('mila', 'adult');
    api.patchFamilySettings.mockResolvedValue({ ...settings, weekStart: 'sunday', version: 'v2' });
    render(<WeekSettings />);
    fireEvent.click(await screen.findByRole('radio', { name: 'Sun' }));
    await waitFor(() => expect(api.patchFamilySettings).toHaveBeenCalledWith({ weekStart: 'sunday' }));
    await waitFor(() => expect(screen.getByRole('radio', { name: 'Sun' })).toHaveAttribute('aria-checked', 'true'));
  });

  it('saves a built-in school holidays list and says up to when it goes', async () => {
    signInAs('mila', 'adult');
    api.patchFamilySettings.mockResolvedValue({ ...settings, termCalendar: 'builtin:school-nl-midden', version: 'v2' });
    render(<WeekSettings />);
    fireEvent.click(await screen.findByRole('button', { name: /School terms/ }));
    fireEvent.click(screen.getByRole('combobox', { name: 'Term calendar' }));
    fireEvent.click(screen.getByRole('option', { name: 'School holidays · Netherlands, region midden' }));
    await waitFor(() => expect(api.patchFamilySettings).toHaveBeenCalledWith({ termCalendar: 'builtin:school-nl-midden' }));
    expect(await screen.findByTestId('builtin-term-note')).toHaveTextContent('up to 25 August 2030');
  });

  it('saves no country, and says what to do under a refused one', async () => {
    signInAs('mila', 'adult');
    vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    api.patchFamilySettings.mockRejectedValue(refusal('country', 'choose one of the countries listed, or none'));
    render(<WeekSettings />);
    fireEvent.click(await screen.findByRole('button', { name: /Public holidays/ }));
    fireEvent.click(screen.getByRole('combobox', { name: 'Country' }));
    fireEvent.click(screen.getByRole('option', { name: 'Germany' }));
    await waitFor(() => expect(api.patchFamilySettings).toHaveBeenCalledWith({ country: 'DE' }));
    expect(await screen.findByText('Choose one of the countries listed, or None.')).toBeInTheDocument();
    expect(screen.queryByText(/choose one of the countries listed, or none$/)).not.toBeInTheDocument();
  });

  it('says what to do under a refused time, not the server’s words', async () => {
    signInAs('mila', 'adult');
    vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    api.patchFamilySettings.mockRejectedValue(refusal('dinnerTime', 'must be a time, HH:MM'));
    render(<WeekSettings />);
    await screen.findByLabelText('Dinner time');
    typeTime('Dinner time', '19:00');
    expect(await screen.findByText('Choose a time such as 18:00.')).toBeInTheDocument();
    expect(screen.queryByText(/must be a time/)).not.toBeInTheDocument();
  });

  it('offers Try again when the settings do not load', async () => {
    signInAs('mila', 'adult');
    api.getFamilySettings.mockRejectedValueOnce(new Error('offline'));
    render(<WeekSettings />);
    fireEvent.click(await screen.findByRole('button', { name: 'Try again' }));
    expect(await screen.findByTestId('family-space-settings')).toBeInTheDocument();
    expect(api.getFamilySettings).toHaveBeenCalledTimes(2);
  });

  it('tells a kid it is for adults and asks nothing', () => {
    signInAs('nina', 'kid');
    render(<WeekSettings />);
    expect(screen.getByText('For the household’s adults.')).toBeInTheDocument();
    expect(api.getFamilySettings).not.toHaveBeenCalled();
  });
});
