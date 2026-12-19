/**
 * @file SharingSettings.test.tsx
 * @description Settings › Who sees what: with more than one calendar a switch picks which; each viewer is a row with the level on the right that opens the levels in place (up to what they may see), and a pick is saved at once; Leave out is a switch; a calendar list that does not load says so.
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CollectionVisibility } from '@/api/devicesTypes';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { SharingSettings } from './SharingSettings';

const api = vi.hoisted(() => ({ getMyCalendars: vi.fn(), getVisibility: vi.fn(), putVisibility: vi.fn(), getPreview: vi.fn() }));
vi.mock('@/api/visibilityApi', () => api);
registerHarbourIcons();

const vis = (over: Partial<CollectionVisibility> = {}): CollectionVisibility => ({
  collection: 'cal1',
  leaveOut: false,
  viewers: [
    { viewer: 'user:mila', label: 'Mila', members: ['mila'], level: 'titles', from: 'default', cap: 'everything', available: true },
    { viewer: 'role:kid', label: 'Kids', members: [], level: 'busy', from: 'default', cap: 'titles', available: true },
    { viewer: 'family-page', label: 'Family page', members: [], level: 'hidden', from: 'default', cap: 'busy', available: false },
  ],
  ...over,
});

beforeEach(() => {
  vi.clearAllMocks();
  useAuthStore.setState({ phase: 'ready', me: { id: 'jelle', email: '', name: 'Jelle', initial: 'J' } });
  useHouseholdStore.setState({ household: { id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [{ id: 'jelle', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: true, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' }] } });
  api.getMyCalendars.mockResolvedValue([{ id: 'cal1', name: 'Personal', work: false }, { id: 'cal2', name: 'Work', work: true }]);
  api.getVisibility.mockResolvedValue(vis());
  api.getPreview.mockResolvedValue({ columns: [] });
});

describe('Who sees what', () => {
  it('shows each viewer’s level and saves a new one at once', async () => {
    api.putVisibility.mockResolvedValue(vis({ viewers: vis().viewers.map((v) => (v.viewer === 'role:kid' ? { ...v, level: 'titles' } : v)) }));
    render(<SharingSettings />);
    const kids = await screen.findByTestId('viewer-role:kid');
    expect(kids).toHaveTextContent('Busy');
    expect(screen.getByTestId('viewer-family-page')).toHaveTextContent('Comes later');
    fireEvent.click(within(kids).getByRole('button'));
    const levels = screen.getByRole('radiogroup', { name: 'What Kids sees' });
    // Kids may see up to titles.
    expect(within(levels).getAllByRole('radio').map((r) => r.textContent)).toEqual(['Hidden', 'Busy', 'Busy + place', 'Titles']);
    fireEvent.click(within(levels).getByRole('radio', { name: 'Titles' }));
    await waitFor(() => expect(api.putVisibility).toHaveBeenCalledWith('cal1', { rules: [{ viewer: 'role:kid', level: 'titles' }] }));
    await waitFor(() => expect(screen.getByTestId('viewer-role:kid')).toHaveTextContent('Titles'));
  });

  it('switches calendars and leaves out free, tentative and private events', async () => {
    api.putVisibility.mockResolvedValue(vis({ collection: 'cal2', leaveOut: true }));
    render(<SharingSettings />);
    fireEvent.click(await screen.findByRole('radio', { name: 'Work' }));
    await waitFor(() => expect(api.getVisibility).toHaveBeenLastCalledWith('cal2'));
    fireEvent.click(await screen.findByRole('switch', { name: 'Leave out events marked free, tentative or private' }));
    await waitFor(() => expect(api.putVisibility).toHaveBeenCalledWith('cal2', { leaveOut: true, rules: [] }));
  });

  it('says so when the calendars do not load', async () => {
    api.getMyCalendars.mockRejectedValue(new Error('offline'));
    render(<SharingSettings />);
    expect(await screen.findByRole('alert')).toHaveTextContent('could not be loaded');
  });
});
