/**
 * @file managedSettings.test.tsx
 * @description Settings under Yard: People shows the adults read-only with "Add person in Yard" and keeps the kids editable with Add kid; Profile shows name and e-mail as rows that lead to Yard while the colour stays Harbour's and saves at once; Sign-in and security has no password form under Yard (the owner too), only a row to Yard.
 */
import { fireEvent, render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Household, Person } from '@/api';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useSuiteStore } from '@/stores/suiteStore';
import { PeopleSettings } from './PeopleSettings';
import { ProfileSettings } from './ProfileSettings';
import { SignInSettings } from './SignInSettings';

const api = vi.hoisted(() => ({ patchPerson: vi.fn(), createPerson: vi.fn(), createInvitation: vi.fn(), removePerson: vi.fn() }));
vi.mock('@/api', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/api')>()), ...api }));
vi.mock('@/api/contactsApi', () => ({ getFamilyCards: vi.fn(() => Promise.resolve([])) }));
vi.mock('@/api/mailApi', () => ({ listAccounts: vi.fn(() => Promise.resolve([])) }));
vi.mock('@/api/sessionsApi', () => ({ getSessions: vi.fn(() => Promise.resolve([])), endSession: vi.fn() }));
vi.mock('./StorageRows', () => ({ StorageRows: () => null }));
vi.mock('./MailCacheCard', () => ({ MailCacheCard: () => null }));
vi.mock('./ServerAddressNotice', () => ({ ServerAddressNotice: () => null }));
vi.mock('./FinishSetupCard', () => ({ FinishSetupCard: () => null }));
vi.mock('@tanstack/react-router', async (importOriginal) => ({ ...(await importOriginal<typeof import('@tanstack/react-router')>()), useBlocker: () => ({ status: 'idle' }) }));

function person(id: string, over: Partial<Person> = {}): Person {
  return { id, name: id, initial: id.charAt(0).toUpperCase(), hue: 'blue', role: 'adult', admin: false, email: `${id.toLowerCase()}@harbour.test`, hasSignIn: true, birthDate: '', schoolGroup: '', ...over };
}

const household: Household = {
  id: 'h1',
  name: 'The Verbeek home',
  timeZone: 'Europe/Amsterdam',
  people: [person('Jelle', { admin: true, owner: true }), person('Mila'), person('Nina', { role: 'kid', hasSignIn: false, email: '' })],
};

function signInAs(id: string) {
  useAuthStore.setState({ phase: 'ready', me: { id, email: `${id.toLowerCase()}@harbour.test`, name: id, initial: id.charAt(0) } });
  useHouseholdStore.setState({ household });
}

beforeEach(() => {
  vi.clearAllMocks();
  useSuiteStore.setState({ info: { managed: true, yardUrl: 'https://box.local', clientId: 'harbour', public: false } });
});

describe('Settings › People under Yard', () => {
  it('shows the adults read-only with a link to add people in Yard, and keeps the kids editable', () => {
    signInAs('Jelle');
    render(<PeopleSettings />);
    expect(screen.getByTestId('managed-strip')).toHaveTextContent('Adults are managed in Yard.');
    expect(screen.getByRole('link', { name: /Open in Yard/ })).toHaveAttribute('href', 'https://box.local/people');
    expect(screen.getByRole('link', { name: /Add person in Yard/ })).toHaveAttribute('href', 'https://box.local/people');
    const adults = within(screen.getByRole('region', { name: 'Adults' }));
    expect(adults.getAllByText(/Signs in with Yard/)).toHaveLength(2);
    expect(adults.queryByRole('button', { name: /^Change / })).toBeNull();
    expect(adults.queryByRole('button', { name: /^Invite / })).toBeNull();
    expect(within(screen.getByRole('region', { name: 'Kids' })).getByRole('button', { name: 'Change Nina' })).toBeVisible();
  });

  it('adds a kid, only a kid, and no adult', async () => {
    api.createPerson.mockResolvedValue(person('Pip', { role: 'kid' }));
    signInAs('Jelle');
    render(<PeopleSettings />);
    expect(screen.queryByRole('button', { name: 'Add a person' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Add kid' }));
    expect(screen.queryByText('Role')).toBeNull();
    fireEvent.change(screen.getByLabelText('New kid: name'), { target: { value: 'Pip' } });
    fireEvent.click(within(screen.getByRole('form', { name: 'Add kid' })).getByRole('button', { name: 'Add kid' }));
    await vi.waitFor(() => expect(api.createPerson).toHaveBeenCalledWith(expect.objectContaining({ name: 'Pip', role: 'kid' })));
  });

  it('does not offer the role choice when changing a kid', () => {
    signInAs('Jelle');
    render(<PeopleSettings />);
    fireEvent.click(screen.getByRole('button', { name: 'Change Nina' }));
    expect(screen.queryByLabelText('Nina: role')).toBeNull();
    expect(screen.getByLabelText('Nina: group')).toBeVisible();
  });
});

describe('Settings › Profile and Sign-in under Yard', () => {
  it('leads name and e-mail to Yard for a member; the colour stays editable, saves at once and only it is sent', async () => {
    signInAs('Mila');
    api.patchPerson.mockResolvedValue(person('Mila'));
    render(<ProfileSettings />);
    expect(screen.getByTestId('managed-strip')).toHaveTextContent('Your name and address are managed in Yard.');
    const rows = screen.getAllByTestId('locked-row');
    expect(rows).toHaveLength(2);
    expect(rows.map((row) => row.textContent ?? '').join(' ')).toContain('mila@harbour.test');
    expect(within(rows[0] as HTMLElement).getByRole('link')).toHaveAttribute('href', 'https://box.local/account');
    expect(screen.queryByLabelText('Name')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Colour/ }));
    fireEvent.click(screen.getByRole('radio', { name: /pink/i }));
    await vi.waitFor(() => expect(api.patchPerson).toHaveBeenCalledWith('Mila', { hue: 'pink' }));
  });

  it('gives a member and the owner no password form, only a row to Yard', () => {
    signInAs('Mila');
    const { unmount } = render(<SignInSettings />);
    expect(screen.getByTestId('locked-row')).toHaveTextContent('Password and two-step');
    expect(screen.queryByText('Change password')).toBeNull();
    unmount();
    signInAs('Jelle');
    render(<SignInSettings />);
    expect(screen.getByTestId('locked-row')).toHaveTextContent('Two-step sign-in');
    expect(screen.queryByText('Change password')).toBeNull();
  });
});
