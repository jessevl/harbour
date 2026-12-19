/**
 * @file security.test.tsx
 * @description Settings › Sign-in and security, Phones and apps and Backups: the signed-in browsers as rows with this one marked and Sign out for another, a failed list with Try again, Sign out everywhere only after the person confirms; an admin's list of everyone's device passwords with Revoke after a confirm (and none for an adult who is not an admin); Backups warns that a backup holds secret.key, makes one and follows it, lets only the owner download and remove (after a confirm) and set the nightly backup, and opens the restore steps in place.
 */
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ConfirmModal } from '@frameer/components';
import type { Household, Person } from '@/api';
import type { BackupsView } from '@/api/backupsApi';
import { useAuthStore } from '@/stores/authStore';
import { useDevicesStore } from '@/stores/devicesStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { BackupsSettings } from './BackupsSettings';
import { DevicesSettings } from './DevicesSettings';
import { SignInSettings } from './SignInSettings';

const api = vi.hoisted(() => ({
  getSessions: vi.fn(),
  endSession: vi.fn(),
  getDevices: vi.fn(),
  getHouseholdDevices: vi.fn(),
  revokeDevice: vi.fn(),
  getBackups: vi.fn(),
  makeBackup: vi.fn(),
  deleteBackup: vi.fn(),
  backupLink: vi.fn(),
  setBackupSchedule: vi.fn(),
}));
vi.mock('@/api/sessionsApi', () => ({ getSessions: api.getSessions, endSession: api.endSession }));
vi.mock('@/api/devicesApi', () => ({ getDevices: api.getDevices, getHouseholdDevices: api.getHouseholdDevices, revokeDevice: api.revokeDevice, createDevice: vi.fn(), renameDevice: vi.fn() }));
// The Drift address row has its own requests; these tests are about the devices.
vi.mock('./DriftAddress', () => ({ DriftAddress: () => null }));
vi.mock('@/api/backupsApi', () => ({
  getBackups: api.getBackups,
  makeBackup: api.makeBackup,
  deleteBackup: api.deleteBackup,
  backupLink: api.backupLink,
  setBackupSchedule: api.setBackupSchedule,
}));

function person(id: string, over: Partial<Person> = {}): Person {
  return { id, name: id, initial: id.charAt(0), hue: 'blue', role: 'adult', admin: false, email: `${id}@harbour.test`, hasSignIn: true, birthDate: '', schoolGroup: '', ...over };
}
const household: Household = { id: 'h1', name: 'Home', timeZone: 'Europe/Amsterdam', people: [person('Jelle', { admin: true }), person('Mila'), person('Nina', { role: 'kid' })] };

function signInAs(id: string) {
  useAuthStore.setState({ phase: 'ready', me: { id, email: `${id}@harbour.test`, name: id, initial: id.charAt(0) } });
  useHouseholdStore.setState({ household });
}

const firefox = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 14.5; rv:132.0) Gecko/20100101 Firefox/132.0';
const iphone = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Version/18.0 Mobile/15E148 Safari/604.1';

beforeEach(() => {
  vi.clearAllMocks();
  useDevicesStore.setState({ devices: [], household: [], loaded: false, error: null, created: null });
  api.getSessions.mockResolvedValue([
    { id: 's1', userAgent: firefox, ip: '192.0.2.1', signedInAt: '2026-11-03T09:30:00Z', lastSeenAt: '2026-11-12T10:00:00Z', current: true },
    { id: 's2', userAgent: iphone, ip: '198.51.100.7', signedInAt: '2026-11-01T08:00:00Z', lastSeenAt: '2026-11-10T20:00:00Z', current: false },
  ]);
  api.endSession.mockResolvedValue(undefined);
  api.getDevices.mockResolvedValue([]);
  api.getHouseholdDevices.mockResolvedValue([{ user: 'Mila', id: 'd1', name: 'Mila’s phone', platform: 'android', lastSeenAt: '', lastClient: '' }]);
  api.revokeDevice.mockResolvedValue(undefined);
});

describe('Sign-in and security', () => {
  it('lists the browsers, marks this one, and signs another out', async () => {
    signInAs('Mila');
    render(<SignInSettings />);
    const list = await screen.findByRole('region', { name: 'Signed-in browsers' });
    const rows = await within(list).findAllByTestId('session-row');
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent('Mac · Firefox');
    expect(rows[0]).toHaveTextContent('This browser');
    expect(rows[1]).toHaveTextContent('iPhone · Safari');
    expect(rows[1]).toHaveTextContent('198.51.100.7');
    fireEvent.click(screen.getByRole('button', { name: 'Sign out iPhone · Safari' }));
    await waitFor(() => expect(api.endSession).toHaveBeenCalledWith('s2'));
    await waitFor(() => expect(api.getSessions).toHaveBeenCalledTimes(2));
  });

  it('signs out everywhere only after the person confirms', async () => {
    signInAs('Mila');
    const everywhere = vi.fn(() => Promise.resolve());
    useAuthStore.setState({ signOutEverywhere: everywhere });
    render(
      <>
        <SignInSettings />
        <ConfirmModal showTitle />
      </>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Sign out everywhere' }));
    expect(everywhere).not.toHaveBeenCalled();
    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveTextContent('Every browser, this one too, must sign in again.');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Sign out everywhere' }));
    await waitFor(() => expect(everywhere).toHaveBeenCalledOnce());
  });

  it('says when the browsers do not load, and tries again', async () => {
    signInAs('Mila');
    api.getSessions.mockRejectedValueOnce(new Error('offline'));
    render(<SignInSettings />);
    fireEvent.click(await screen.findByRole('button', { name: 'Try again' }));
    expect(await screen.findAllByTestId('session-row')).toHaveLength(2);
  });
});

describe('Everyone’s devices', () => {
  it('shows an admin every device password of the household and revokes one after a confirm', async () => {
    signInAs('Jelle');
    render(
      <>
        <DevicesSettings />
        <ConfirmModal showTitle />
      </>,
    );
    const row = await screen.findByTestId('household-device-row');
    expect(row).toHaveTextContent('Mila’s phone');
    expect(row).toHaveTextContent('Mila · Android (DAVx⁵) · Not used yet');
    fireEvent.click(within(row).getByRole('button', { name: 'Revoke Mila’s phone of Mila' }));
    expect(api.revokeDevice).not.toHaveBeenCalled();
    const dialog = await screen.findByRole('dialog');
    api.getHouseholdDevices.mockResolvedValue([]);
    fireEvent.click(within(dialog).getByRole('button', { name: 'Revoke' }));
    await waitFor(() => expect(api.revokeDevice).toHaveBeenCalledWith('d1'));
    await waitFor(() => expect(screen.queryByTestId('household-device-row')).toBeNull());
  });

  it('shows no household devices to an adult who is not an admin', async () => {
    signInAs('Mila');
    render(<DevicesSettings />);
    await screen.findByRole('region', { name: 'Devices' });
    expect(screen.queryByTestId('household-devices')).toBeNull();
    expect(api.getHouseholdDevices).not.toHaveBeenCalled();
  });
});

function backups(over: Partial<BackupsView> = {}): BackupsView {
  return {
    backups: [{ key: 'harbour_20261112_090000.zip', size: 3 * 1024 * 1024, modified: '2026-11-12T09:00:00Z', auto: false }],
    making: null,
    failed: '',
    schedule: { enabled: false, keep: 7, custom: false },
    owner: 'Jelle',
    canManage: true,
    ...over,
  };
}

describe('Backups', () => {
  it('warns that a backup holds the server’s key, and opens the restore steps in place', async () => {
    signInAs('Jelle');
    api.getBackups.mockResolvedValue(backups());
    render(<BackupsSettings />);
    await screen.findByTestId('backup-row');
    expect(screen.getByRole('alert')).toHaveTextContent('secret.key');
    expect(screen.getByText('Mail stays at the provider and is left out.')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /Restore a backup/ }));
    expect(screen.getByRole('group', { name: 'Restore a backup' })).toHaveTextContent('Unzip the backup into it');
  });

  it('says when the backups do not load', async () => {
    signInAs('Jelle');
    api.getBackups.mockRejectedValue(new Error('offline'));
    render(<BackupsSettings />);
    expect(await screen.findByTestId('backups-error')).toHaveTextContent('Could not read the backups');
  });

  it('makes a backup and follows it until it is done', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      signInAs('Jelle');
      api.getBackups.mockResolvedValueOnce(backups({ backups: [] }));
      api.makeBackup.mockResolvedValue(undefined);
      api.getBackups.mockResolvedValueOnce(backups({ backups: [], making: { name: 'harbour_x.zip', bytes: 2048 } }));
      api.getBackups.mockResolvedValue(backups());
      render(<BackupsSettings />);
      fireEvent.click(await screen.findByRole('button', { name: 'Make a backup now' }));
      await screen.findByText('Making a backup… 2 KB written');
      expect(screen.getByRole('progressbar', { name: 'Backup progress' })).toBeInTheDocument();
      await act(async () => {
        await vi.advanceTimersByTimeAsync(1600);
      });
      await screen.findByTestId('backup-row');
      expect(screen.queryByText(/Making a backup…/)).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it('lets the owner remove a backup after a confirm and set the nightly backup', async () => {
    signInAs('Jelle');
    api.getBackups.mockResolvedValue(backups());
    api.deleteBackup.mockResolvedValue(undefined);
    api.setBackupSchedule.mockResolvedValue({ enabled: true, keep: 7, custom: false });
    render(
      <>
        <BackupsSettings />
        <ConfirmModal showTitle />
      </>,
    );
    const row = await screen.findByTestId('backup-row');
    expect(row).toHaveTextContent('Made by hand');
    expect(row).toHaveTextContent('3.0 MB');
    fireEvent.click(within(row).getByRole('button', { name: 'Remove harbour_20261112_090000.zip' }));
    expect(api.deleteBackup).not.toHaveBeenCalled();
    fireEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(api.deleteBackup).toHaveBeenCalledWith('harbour_20261112_090000.zip'));
    fireEvent.click(screen.getByRole('switch'));
    await waitFor(() => expect(api.setBackupSchedule).toHaveBeenCalledWith(true, 7));
  });

  it('lets another admin make backups but not download, remove or schedule them', async () => {
    signInAs('Jelle');
    api.getBackups.mockResolvedValue(backups({ canManage: false, owner: 'Jelle' }));
    render(<BackupsSettings />);
    const row = await screen.findByTestId('backup-row');
    expect(within(row).queryByRole('button')).toBeNull();
    expect(screen.getByText(/Only Jelle can download, remove and schedule backups/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Make a backup now' })).toBeEnabled();
    expect(screen.getByRole('switch')).toBeDisabled();
  });

  it('is only for admins', () => {
    signInAs('Mila');
    render(<BackupsSettings />);
    expect(screen.getByText('For the household’s admins.')).toBeInTheDocument();
    expect(api.getBackups).not.toHaveBeenCalled();
  });
});
