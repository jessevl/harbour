/**
 * @file PeopleEditing.test.tsx
 * @description Settings › People for admins: the household's name and zone as rows that open in place (a zone change asks first and follows the rebuild; a member only sees them), what a person is (Admin, Member or Kid) with what it does, Remove with what goes, the owner who cannot be removed, that an adult who signs in is never offered Kid, and the Admin choice when adding an adult.
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ConfirmModal } from '@frameer/components';
import type { Household, Person } from '@/api';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { PeopleSettings } from './PeopleSettings';

const api = vi.hoisted(() => ({
  patchPerson: vi.fn(),
  patchHousehold: vi.fn(),
  removePerson: vi.fn(),
  createPerson: vi.fn(),
  createInvitation: vi.fn(),
  getHousehold: vi.fn(),
  subscribeHousehold: vi.fn(() => Promise.resolve(() => Promise.resolve())),
}));
const jobs = vi.hoisted(() => ({ followJob: vi.fn() }));

vi.mock('@/api', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/api')>()), ...api }));
vi.mock('@/api/jobsApi', () => jobs);
vi.mock('@/api/contactsApi', () => ({ getFamilyCards: vi.fn(() => Promise.resolve([])) }));
vi.mock('@/api/mailApi', () => ({ listAccounts: vi.fn(() => Promise.resolve([])) }));
vi.mock('./StorageRows', () => ({ StorageRows: () => null }));
vi.mock('./MailCacheCard', () => ({ MailCacheCard: () => null }));
vi.mock('./ServerAddressNotice', () => ({ ServerAddressNotice: () => null }));
vi.mock('@tanstack/react-router', async (importOriginal) => ({ ...(await importOriginal<typeof import('@tanstack/react-router')>()), useBlocker: () => ({ status: 'idle' }) }));

function person(id: string, over: Partial<Person> = {}): Person {
  return { id, name: id, initial: id.charAt(0).toUpperCase(), hue: 'blue', role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '', ...over };
}

const household: Household = {
  id: 'h1',
  name: 'The Verbeek home',
  timeZone: 'Europe/Amsterdam',
  people: [person('Jelle', { admin: true, owner: true }), person('Mila', { admin: true }), person('Nina', { role: 'kid', hasSignIn: false })],
};

function renderAs(id: string) {
  useAuthStore.setState({ phase: 'ready', me: { id, email: `${id}@harbour.test`, name: id, initial: id.charAt(0) } });
  useHouseholdStore.setState({ household });
  return render(
    <>
      <PeopleSettings />
      <ConfirmModal showTitle />
    </>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  api.getHousehold.mockResolvedValue(household);
});

describe('the household', () => {
  it('asks before changing the zone, says what moves, and follows the rebuild', async () => {
    renderAs('Jelle');
    api.patchHousehold.mockResolvedValue({ household: { ...household, timeZone: 'Europe/London' }, zoneJob: 'job1' });
    jobs.followJob.mockResolvedValue(undefined);
    fireEvent.click(screen.getByRole('button', { name: /^Time zone/ }));
    fireEvent.change(within(screen.getByRole('form', { name: 'Time zone' })).getByLabelText('Time zone'), { target: { value: 'Europe/London' } });
    fireEvent.click(within(screen.getByRole('form', { name: 'Time zone' })).getByRole('button', { name: 'Save' }));
    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveTextContent('Events without a time zone and dinners follow the new zone');
    expect(api.patchHousehold).not.toHaveBeenCalled();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Change the time zone' }));
    await waitFor(() => expect(api.patchHousehold).toHaveBeenCalledWith({ timeZone: 'Europe/London' }));
    await waitFor(() => expect(jobs.followJob).toHaveBeenCalledWith('job1', expect.any(Function)));
  });

  it('saves a new name without asking', async () => {
    renderAs('Jelle');
    api.patchHousehold.mockResolvedValue({ household: { ...household, name: 'Home' }, zoneJob: '' });
    fireEvent.click(screen.getByRole('button', { name: /^Household/ }));
    fireEvent.change(within(screen.getByRole('form', { name: 'Household name' })).getByLabelText('Household name'), { target: { value: 'Home' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(api.patchHousehold).toHaveBeenCalledWith({ name: 'Home' }));
  });

  it('refuses a zone that is not one', () => {
    renderAs('Jelle');
    fireEvent.click(screen.getByRole('button', { name: /^Time zone/ }));
    fireEvent.change(within(screen.getByRole('form', { name: 'Time zone' })).getByLabelText('Time zone'), { target: { value: 'Nowhere' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(api.patchHousehold).not.toHaveBeenCalled();
  });

  it('shows a member the name and zone without a way to change them', () => {
    household.people[1] = person('Mila');
    try {
      renderAs('Mila');
      expect(screen.getByRole('region', { name: 'Household' })).toHaveTextContent('Europe/Amsterdam');
      expect(screen.queryByRole('button', { name: /^Time zone/ })).toBeNull();
      expect(screen.queryByRole('button', { name: /^Change / })).toBeNull();
    } finally {
      household.people[1] = person('Mila', { admin: true });
    }
  });
});

describe('a person', () => {
  it('makes an admin a member after saying what it does', async () => {
    renderAs('Jelle');
    api.patchPerson.mockResolvedValue(person('Mila', { admin: false }));
    fireEvent.click(screen.getByRole('button', { name: 'Change Mila' }));
    fireEvent.click(screen.getByRole('combobox', { name: 'Mila: role' }));
    fireEvent.click(await screen.findByRole('option', { name: 'Member' }));
    fireEvent.click(within(screen.getByRole('form', { name: 'Change Mila' })).getByRole('button', { name: 'Save' }));
    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveTextContent('Make Mila a member?');
    expect(dialog).toHaveTextContent('Mila can no longer change the household');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Change' }));
    await waitFor(() => expect(api.patchPerson).toHaveBeenCalledWith('Mila', { admin: false }));
  });

  it('never offers Kid to an adult who signs in, but offers Member and Admin to a kid', async () => {
    renderAs('Jelle');
    fireEvent.click(screen.getByRole('button', { name: 'Change Mila' }));
    fireEvent.click(screen.getByRole('combobox', { name: 'Mila: role' }));
    expect(await screen.findByRole('option', { name: 'Admin' })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: 'Kid' })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('option', { name: 'Admin' }));
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Change Nina' }));
    fireEvent.click(screen.getByRole('combobox', { name: 'Nina: role' }));
    expect(await screen.findByRole('option', { name: 'Member' })).toBeInTheDocument();
    expect(screen.getByRole('option', { name: 'Kid' })).toBeInTheDocument();
  });

  it('removes a person after saying what goes', async () => {
    renderAs('Jelle');
    api.removePerson.mockResolvedValue(undefined);
    fireEvent.click(screen.getByRole('button', { name: 'Change Nina' }));
    fireEvent.click(screen.getByRole('button', { name: 'Remove Nina…' }));
    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveTextContent("Nina's care");
    expect(dialog).toHaveTextContent('This cannot be undone.');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Remove Nina' }));
    await waitFor(() => expect(api.removePerson).toHaveBeenCalledWith('Nina'));
  });

  it('keeps the owner an adult admin who cannot be removed', () => {
    renderAs('Mila');
    fireEvent.click(screen.getByRole('button', { name: 'Change Jelle' }));
    const form = screen.getByRole('form', { name: 'Change Jelle' });
    expect(within(form).queryByRole('button', { name: /Remove/ })).not.toBeInTheDocument();
    expect(within(form).getByRole('combobox', { name: 'Jelle: role' })).toBeDisabled();
    expect(form).toHaveTextContent('The owner stays an admin and cannot be removed.');
  });

  it('adds an adult as an admin', async () => {
    renderAs('Jelle');
    api.createPerson.mockResolvedValue(person('Koos'));
    fireEvent.click(screen.getByRole('button', { name: 'Add a person' }));
    fireEvent.change(screen.getByLabelText('New person: name'), { target: { value: 'Koos' } });
    fireEvent.click(screen.getByRole('combobox', { name: 'New person: role' }));
    fireEvent.click(await screen.findByRole('option', { name: 'Admin' }));
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(api.createPerson).toHaveBeenCalledWith({ name: 'Koos', role: 'adult', admin: true }));
  });
});
