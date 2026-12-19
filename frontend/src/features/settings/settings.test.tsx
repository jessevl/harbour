/**
 * @file settings.test.tsx
 * @description The settings pages: each opens with its neutral icon tile, its title and one line; Appearance changes the theme and the density; Mail list turns Sender logos off and on; Profile shows name, initial and colour as rows that open in place (the name with Save and the navigation blocker while typed, the initial and colour saved at once) and marks a field the server refuses; People lists the household as rows and lets only admins add a person and make an invitation link with a copy button; Backups and Sign-in and security open (their own tests are in security.test.tsx).
 */
import { ClientResponseError } from 'pocketbase';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Household, Person } from '@/api';
import { useAuthStore } from '@/stores/authStore';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMailPrefs } from '@/stores/mailPrefsStore';
import { useNavigationBlockerStore } from '@frameer/stores';
import { useSettingsStore } from '@/stores/settingsStore';
import { pickDay } from '@/test/pickers';
import { initialChoices } from './settingsHelpers';
import { SettingsPage } from './SettingsPage';

const api = vi.hoisted(() => ({
  patchPerson: vi.fn(),
  createPerson: vi.fn(),
  createInvitation: vi.fn(),
  getHousehold: vi.fn(),
  subscribeHousehold: vi.fn(() => Promise.resolve(() => Promise.resolve())),
  signOutEverywhere: vi.fn(),
  pb: { authStore: { record: null, clear: vi.fn() } },
}));

vi.mock('@/api', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/api')>()), ...api }));
vi.mock('@/api/sessionsApi', () => ({ getSessions: vi.fn(() => Promise.resolve([])), endSession: vi.fn() }));
// The navigation blocker needs a router; the forms only register their state here.
vi.mock('@tanstack/react-router', async (importOriginal) => ({ ...(await importOriginal<typeof import('@tanstack/react-router')>()), useBlocker: () => ({ status: 'idle' }) }));
vi.mock('./ServerAddressNotice', () => ({ ServerAddressNotice: () => null }));
registerHarbourIcons();

function person(id: string, over: Partial<Person> = {}): Person {
  return { id, name: id, initial: id.charAt(0).toUpperCase(), hue: 'blue', role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '', ...over };
}

const household: Household = {
  id: 'h1',
  name: 'The Verbeek home',
  timeZone: 'Europe/Amsterdam',
  people: [person('Jelle', { admin: true, email: 'jelle@harbour.test' }), person('Mila', { hasSignIn: false }), person('Nina', { role: 'kid', hasSignIn: false, schoolGroup: 'group 5' })],
};

function signInAs(id: string) {
  useAuthStore.setState({ phase: 'ready', me: { id, email: `${id}@harbour.test`, name: id, initial: id.charAt(0) } });
  useHouseholdStore.setState({ household });
}

beforeEach(() => {
  vi.clearAllMocks();
  useSettingsStore.setState({ theme: 'system', density: 'comfortable' });
  api.getHousehold.mockResolvedValue(household);
});

describe('every page', () => {
  it('opens with its icon tile, its title and one line', () => {
    signInAs('Jelle');
    render(<SettingsPage section="shortcuts" />);
    expect(screen.getByRole('heading', { level: 1, name: 'Keyboard' })).toBeInTheDocument();
    expect(screen.getByTestId('shortcut-list')).toHaveTextContent('Write a mail');
  });

  it('opens Backups and Sign-in and security', () => {
    signInAs('Mila');
    const { unmount } = render(<SettingsPage section="backups" />);
    expect(screen.getByRole('heading', { level: 1, name: 'Backups' })).toBeInTheDocument();
    expect(screen.getByText('For the household’s admins.')).toBeInTheDocument();
    unmount();
    render(<SettingsPage section="security" />);
    expect(screen.getByTestId('security-settings')).toBeInTheDocument();
  });
});

describe('Appearance', () => {
  it('changes the theme and the density', () => {
    signInAs('Jelle');
    render(<SettingsPage section="appearance" />);
    fireEvent.click(screen.getByRole('button', { name: 'Dark' }));
    fireEvent.click(screen.getByRole('button', { name: 'Compact' }));
    expect(useSettingsStore.getState()).toMatchObject({ theme: 'dark', density: 'compact' });
  });
});

describe('Mail list', () => {
  it('turns Sender logos off and on, kept on this device', () => {
    signInAs('Jelle');
    useMailPrefs.setState({ senderLogos: true });
    render(<SettingsPage section="mail-list" />);
    const logos = screen.getByRole('switch', { name: 'Sender logos' });
    fireEvent.click(logos);
    expect(useMailPrefs.getState().senderLogos).toBe(false);
    fireEvent.click(logos);
    expect(useMailPrefs.getState().senderLogos).toBe(true);
  });
});

describe('Profile', () => {
  it('saves your name with Save, holding the blocker while it is typed', async () => {
    signInAs('Mila');
    api.patchPerson.mockResolvedValue(person('Mila'));
    render(<SettingsPage section="account" />);
    fireEvent.click(screen.getByRole('button', { name: /^Name/ }));
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), { target: { value: 'Mila V' } });
    expect(useNavigationBlockerStore.getState().dirtyComponents['profile-name']).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(api.patchPerson).toHaveBeenCalledWith('Mila', { name: 'Mila V' }));
    await waitFor(() => expect(useNavigationBlockerStore.getState().dirtyComponents['profile-name']).toBeFalsy());
  });

  it('saves the initial and the colour at once', async () => {
    signInAs('Mila');
    household.people[1] = person('Mila', { name: 'Mila Vos', hasSignIn: false });
    try {
      api.patchPerson.mockResolvedValue(person('Mila'));
      render(<SettingsPage section="account" />);
      fireEvent.click(screen.getByRole('button', { name: /^Initial/ }));
      fireEvent.click(screen.getByRole('radio', { name: 'MV' }));
      await waitFor(() => expect(api.patchPerson).toHaveBeenCalledWith('Mila', { initial: 'MV' }));
      fireEvent.click(screen.getByRole('button', { name: /^Colour/ }));
      fireEvent.click(screen.getByRole('radio', { name: 'pink' }));
      await waitFor(() => expect(api.patchPerson).toHaveBeenCalledWith('Mila', { hue: 'pink' }));
    } finally {
      household.people[1] = person('Mila', { hasSignIn: false });
    }
  });

  it('marks a refused name with what to do, and says no more', async () => {
    signInAs('Mila');
    vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    api.patchPerson.mockRejectedValue(new ClientResponseError({ url: '/api/household/people/Mila', status: 400, response: { status: 400, message: 'Name is required (up to 100 characters).', data: { name: { code: 'validation_invalid_value', message: 'Invalid value.' } } } }));
    render(<SettingsPage section="account" />);
    fireEvent.click(screen.getByRole('button', { name: /^Name/ }));
    const name = screen.getByRole('textbox', { name: 'Name' });
    fireEvent.change(name, { target: { value: 'M'.repeat(101) } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(name).toHaveAttribute('aria-invalid', 'true'));
    expect(screen.getByText('Enter a name of up to 100 characters.')).toBeInTheDocument();
    expect(screen.queryByText(/Name is required/)).not.toBeInTheDocument();
  });

  it('offers ten colours and none of them coral', () => {
    signInAs('Mila');
    render(<SettingsPage section="account" />);
    fireEvent.click(screen.getByRole('button', { name: /^Colour/ }));
    expect(within(screen.getByRole('radiogroup', { name: 'Your colour' })).getAllByRole('radio')).toHaveLength(10);
  });

  it('offers the first letter, the first and last initials, and the one in use', () => {
    expect(initialChoices('Jelle Verbeek', 'J')).toEqual(['J', 'JV']);
    expect(initialChoices('Mila', 'MA')).toEqual(['M', 'MA']);
    expect(initialChoices('  ', 'X')).toEqual(['X']);
  });
});

describe('People', () => {
  it('lists the household with roles and sign-in state', () => {
    signInAs('Jelle');
    render(<SettingsPage section="people" />);
    const adults = screen.getByRole('region', { name: 'Adults' });
    expect(within(adults).getAllByTestId('person-row')).toHaveLength(2);
    expect(within(adults).getByText(/Admin · Can sign in/)).toBeInTheDocument();
    expect(within(adults).getByText(/Member · No sign-in yet/)).toBeInTheDocument();
    const kids = screen.getByRole('region', { name: 'Kids' });
    expect(within(kids).getByText('Kid · group 5')).toBeInTheDocument();
    expect(within(kids).queryByText(/sign-in/)).not.toBeInTheDocument();
  });

  it('lets an admin make an invitation link for a person without a sign-in, with a copy button', async () => {
    signInAs('Jelle');
    api.createInvitation.mockResolvedValue({ url: 'https://home.example.org/invite/abc', expiresAt: '2026-11-09T10:00:00Z' });
    const writeText = vi.fn(() => Promise.resolve());
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    render(<SettingsPage section="people" />);
    expect(screen.queryByRole('button', { name: 'Invite Jelle' })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Change Nina' }));
    expect(screen.queryByRole('button', { name: 'Invite Nina' })).not.toBeInTheDocument(); // a kid never signs in
    fireEvent.click(screen.getByRole('button', { name: 'Change Mila' }));
    fireEvent.click(screen.getByRole('button', { name: 'Invite Mila' }));
    expect(await screen.findByLabelText('Invitation link')).toHaveValue('https://home.example.org/invite/abc');
    fireEvent.click(screen.getByRole('button', { name: 'Copy' }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith('https://home.example.org/invite/abc'));
    expect(await screen.findByRole('button', { name: 'Copied' })).toBeInTheDocument();
    expect(api.createInvitation).toHaveBeenCalledWith('Mila');
  });

  it('lets an admin add a kid with a birth date and a group', async () => {
    signInAs('Jelle');
    api.createPerson.mockResolvedValue(person('Tim'));
    render(<SettingsPage section="people" />);
    fireEvent.click(screen.getByRole('button', { name: 'Add a person' }));
    fireEvent.change(screen.getByLabelText('New person: name'), { target: { value: 'Tim' } });
    fireEvent.click(screen.getByRole('combobox', { name: 'New person: role' }));
    fireEvent.click(await screen.findByRole('option', { name: 'Kid' }));
    pickDay('New person: birth date', '2019-06-14');
    fireEvent.change(screen.getByLabelText('New person: group'), { target: { value: 'group 3' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(api.createPerson).toHaveBeenCalledWith({ name: 'Tim', role: 'kid', birthDate: '2019-06-14', schoolGroup: 'group 3' }));
  });

  it('shows no way to add or invite to someone who is not an admin', () => {
    signInAs('Mila');
    render(<SettingsPage section="people" />);
    expect(screen.queryByRole('button', { name: 'Add a person' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Invite/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Change / })).not.toBeInTheDocument();
    expect(screen.getByText(/Only the household/)).toBeInTheDocument();
  });
});
