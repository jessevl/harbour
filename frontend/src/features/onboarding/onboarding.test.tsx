/**
 * @file onboarding.test.tsx
 * @description First run and invitations: the setup screen sends the household, the admin and the listed people to POST /api/setup and opens onboarding for the admin; first run, the invitation page and the claim page take the password twice and say so when the two differ; the invitation page greets the person by name with the inviter, accepts with an e-mail and a password, and says something calm for a link that is gone. On a device where someone is signed in it first says who, counts their changes not sent, and asks: staying keeps them; joining empties the device for the new person and loads the app afresh.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { ClientResponseError } from 'pocketbase';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { claimDevice } from '@/sync/deviceOwner';
import { enqueue, offlineDb } from '@/sync/offlineDb';
import { ClaimPage } from './ClaimPage';
import { InvitePage } from './InvitePage';
import { SetupScreen } from './SetupScreen';

const api = vi.hoisted(() => ({
  getConfig: vi.fn(() => Promise.resolve({ version: 'test', serverName: 'harbour.test', needsSetup: true, fake: false, davUrl: '', publicUrl: '', contact: '' })),
  postSetup: vi.fn(),
  getInvitation: vi.fn(),
  acceptInvitation: vi.fn(),
  getClaim: vi.fn(),
  acceptClaim: vi.fn(),
  pb: { authStore: { record: { id: 'u1', name: 'Jelle', email: 'jelle@example.org' } as { id: string; name: string; email: string }, clear: vi.fn() } },
}));
const navigate = vi.hoisted(() => vi.fn());

vi.mock('@/api', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/api')>()), ...api }));
vi.mock('@/pictures', () => ({ SectionPicture: () => <span /> }));
vi.mock('@tanstack/react-router', async (importOriginal) => ({ ...(await importOriginal<typeof import('@tanstack/react-router')>()), useNavigate: () => navigate }));

const household = { id: 'h1', name: 'Home', timeZone: 'Europe/Amsterdam', people: [] };

/** The password and its repeat (the same unless said). */
function typePasswords(password: string, repeat = password) {
  fireEvent.change(screen.getByLabelText('Password'), { target: { value: password } });
  fireEvent.change(screen.getByLabelText('Repeat the password'), { target: { value: repeat } });
}

beforeEach(() => {
  vi.clearAllMocks();
  api.pb.authStore.record = { id: 'u1', name: 'Jelle', email: 'jelle@example.org' };
  window.location.hash = '#setup=abc123';
  useAuthStore.setState({ phase: 'setup', me: null });
  useHouseholdStore.getState().stop();
});

describe('SetupScreen', () => {
  it('asks for the secret and says where to find it when the link carried none', () => {
    window.location.hash = '';
    render(<SetupScreen />);
    expect(screen.getByLabelText(/Setup secret/)).toHaveValue('');
    expect(screen.getByText(/printed in Harbour.s log when it started/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Create the household' })).toBeDisabled();
  });

  it('sends the household, the admin and the people, then opens onboarding for the admin', async () => {
    api.postSetup.mockResolvedValue(household);
    render(<SetupScreen />);
    expect(window.location.hash).toBe('');
    fireEvent.change(screen.getByLabelText('Household name'), { target: { value: ' The Verbeek home ' } });
    fireEvent.change(screen.getByLabelText('Your name'), { target: { value: 'Jelle' } });
    fireEvent.change(screen.getByLabelText('Email address'), { target: { value: 'Jelle@Example.org' } });
    typePasswords('a long enough password');
    fireEvent.click(screen.getByRole('button', { name: 'Add a person' }));
    fireEvent.change(screen.getByLabelText('Person 1: name'), { target: { value: 'Mila' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create the household' }));

    await waitFor(() => expect(api.postSetup).toHaveBeenCalledTimes(1));
    const body = api.postSetup.mock.calls[0]?.[0];
    expect(api.postSetup.mock.calls[0]?.[1]).toBe('abc123');
    expect(body.household.name).toBe('The Verbeek home');
    expect(body.household.timeZone).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone);
    expect(body.admin).toEqual({ name: 'Jelle', email: 'jelle@example.org', password: 'a long enough password' });
    expect(body.people).toEqual([{ name: 'Mila', role: 'adult' }]);
    await waitFor(() => expect(useAuthStore.getState().phase).toBe('ready'));
    expect(useHouseholdStore.getState().household?.name).toBe('Home');
    expect(navigate).toHaveBeenCalledWith({ to: '/onboarding' });
  });

  it('asks for the same password twice', async () => {
    render(<SetupScreen />);
    fireEvent.change(screen.getByLabelText('Household name'), { target: { value: 'Home' } });
    fireEvent.change(screen.getByLabelText('Your name'), { target: { value: 'Jelle' } });
    fireEvent.change(screen.getByLabelText('Email address'), { target: { value: 'j@example.org' } });
    typePasswords('a long enough password', 'a long enough pasword');
    fireEvent.click(screen.getByRole('button', { name: 'Create the household' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('The two passwords do not match');
    expect(api.postSetup).not.toHaveBeenCalled();
  });

  it('asks for a password of ten characters before it sends anything', async () => {
    render(<SetupScreen />);
    fireEvent.change(screen.getByLabelText('Household name'), { target: { value: 'Home' } });
    fireEvent.change(screen.getByLabelText('Your name'), { target: { value: 'Jelle' } });
    fireEvent.change(screen.getByLabelText('Email address'), { target: { value: 'j@example.org' } });
    typePasswords('short');
    fireEvent.click(screen.getByRole('button', { name: 'Create the household' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('at least 10 characters');
    expect(api.postSetup).not.toHaveBeenCalled();
  });

  it('keeps the button off until the household, the admin and the password are filled in', () => {
    render(<SetupScreen />);
    expect(screen.getByRole('button', { name: 'Create the household' })).toBeDisabled();
  });
});

describe('InvitePage', () => {
  const invitation = { person: { name: 'Mila', initial: 'M', hue: 'orange' }, householdName: 'The Verbeek home', invitedBy: 'Jelle' };

  it('welcomes the person by name and says who set Harbour up', async () => {
    api.getInvitation.mockResolvedValue(invitation);
    render(<InvitePage token="abc" />);
    expect(await screen.findByRole('heading', { name: 'Welcome, Mila.' })).toBeInTheDocument();
    expect(screen.getByText('Jelle set up Harbour for your family.')).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Mila' })).toBeInTheDocument();
  });

  it('accepts with an e-mail and a password, signs in and opens onboarding', async () => {
    api.getInvitation.mockResolvedValue(invitation);
    api.acceptInvitation.mockResolvedValue(undefined);
    render(<InvitePage token="abc" />);
    fireEvent.change(await screen.findByLabelText('Email address'), { target: { value: 'Mila@Example.org' } });
    typePasswords('a long enough password');
    fireEvent.click(screen.getByRole('button', { name: 'Join the household' }));
    await waitFor(() => expect(api.acceptInvitation).toHaveBeenCalledWith('abc', 'mila@example.org', 'a long enough password'));
    await waitFor(() => expect(navigate).toHaveBeenCalledWith({ to: '/onboarding' }));
    expect(useAuthStore.getState().phase).toBe('ready');
  });

  it('does not accept two different passwords', async () => {
    api.getInvitation.mockResolvedValue(invitation);
    render(<InvitePage token="abc" />);
    fireEvent.change(await screen.findByLabelText('Email address'), { target: { value: 'mila@example.org' } });
    typePasswords('a long enough password', 'another long password');
    fireEvent.click(screen.getByRole('button', { name: 'Join the household' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('The two passwords do not match');
    expect(api.acceptInvitation).not.toHaveBeenCalled();
  });

  describe('on a device where someone is signed in', () => {
    const jelle = { id: 'u1', email: 'jelle@example.org', name: 'Jelle', initial: 'J' };
    const assign = vi.fn();
    const original = window.location;

    beforeEach(async () => {
      await Promise.all(offlineDb.tables.map((t) => t.clear()));
      await claimDevice('u1');
      useAuthStore.setState({ phase: 'ready', me: jelle });
      api.getInvitation.mockResolvedValue(invitation);
      Object.defineProperty(window, 'location', { configurable: true, value: { ...original, assign } });
    });

    afterEach(() => Object.defineProperty(window, 'location', { configurable: true, value: original }));

    it('says who is signed in and asks before the form; staying keeps them', async () => {
      render(<InvitePage token="abc" />);
      expect(await screen.findByRole('heading', { name: 'Jelle is signed in on this device' })).toBeInTheDocument();
      expect(screen.queryByLabelText('Email address')).not.toBeInTheDocument();
      fireEvent.click(screen.getByRole('button', { name: 'Stay signed in as Jelle' }));
      expect(navigate).toHaveBeenCalledWith({ to: '/' });
      expect(api.acceptInvitation).not.toHaveBeenCalled();
    });

    it('counts the changes not sent and says joining drops them', async () => {
      await enqueue({ hlc: 'a', op: 'card.delete', target: 'c1', body: null });
      await enqueue({ hlc: 'b', op: 'card.delete', target: 'c2', body: null });
      render(<InvitePage token="abc" />);
      expect(await screen.findByText(/Jelle has 2 changes not sent yet\. Joining drops them\./)).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Drop them and join as Mila' })).toBeInTheDocument();
    });

    it('joins after the person agrees: the device is emptied for Mila and the app loads afresh at onboarding', async () => {
      await enqueue({ hlc: 'a', op: 'card.delete', target: 'c1', body: null });
      api.acceptInvitation.mockImplementation(async () => {
        api.pb.authStore.record = { id: 'm1', name: 'Mila', email: 'mila@example.org' };
      });
      render(<InvitePage token="abc" />);
      fireEvent.click(await screen.findByRole('button', { name: 'Drop it and join as Mila' }));
      fireEvent.change(await screen.findByLabelText('Email address'), { target: { value: 'mila@example.org' } });
      typePasswords('a long enough password');
      fireEvent.click(screen.getByRole('button', { name: 'Join the household' }));
      await waitFor(() => expect(assign).toHaveBeenCalledWith('/onboarding'));
      expect(api.acceptInvitation).toHaveBeenCalledWith('abc', 'mila@example.org', 'a long enough password');
      expect(await offlineDb.queue.count()).toBe(0);
      expect(await offlineDb.meta.get('owner')).toEqual({ key: 'owner', value: 'm1' });
      expect(navigate).not.toHaveBeenCalled();
    });

    it('keeps Jelle signed in and his changes when joining fails', async () => {
      await enqueue({ hlc: 'a', op: 'card.delete', target: 'c1', body: null });
      api.acceptInvitation.mockRejectedValue(new ClientResponseError({ status: 409, response: { message: 'This e-mail address belongs to someone else.' } }));
      render(<InvitePage token="abc" />);
      fireEvent.click(await screen.findByRole('button', { name: 'Drop it and join as Mila' }));
      fireEvent.change(await screen.findByLabelText('Email address'), { target: { value: 'mila@example.org' } });
      typePasswords('a long enough password');
      fireEvent.click(screen.getByRole('button', { name: 'Join the household' }));
      expect(await screen.findByText('This e-mail address belongs to someone else.')).toBeInTheDocument();
      expect(assign).not.toHaveBeenCalled();
      expect(await offlineDb.queue.count()).toBe(1);
    });
  });

  it('is a calm message for a link that is unknown, used or expired', async () => {
    api.getInvitation.mockRejectedValue(new ClientResponseError({ status: 404, response: { message: 'not found' } }));
    render(<InvitePage token="gone" />);
    expect(await screen.findByRole('heading', { name: 'This link has done its job' })).toBeInTheDocument();
    expect(screen.getByText(/Ask the person who set up Harbour/)).toBeInTheDocument();
  });
});

describe('ClaimPage', () => {
  const claim = { name: 'Jelle', email: 'jelle@example.com', householdName: 'The Verbeeks', managed: false };

  it('greets the first admin with the address already filled and asks only for a password', async () => {
    api.getClaim.mockResolvedValue(claim);
    api.acceptClaim.mockResolvedValue(undefined);
    render(<ClaimPage token="tok" />);
    expect(await screen.findByRole('heading', { name: 'Welcome, Jelle.' })).toBeInTheDocument();
    expect(screen.getByLabelText('Email address')).toHaveValue('jelle@example.com');
    typePasswords('a long enough password');
    fireEvent.click(screen.getByRole('button', { name: 'Open Harbour' }));
    await waitFor(() => expect(api.acceptClaim).toHaveBeenCalledWith('tok', 'a long enough password'));
    await waitFor(() => expect(navigate).toHaveBeenCalledWith({ to: '/onboarding' }));
  });

  it('under Yard has no password field and opens Harbour with one button', async () => {
    api.getClaim.mockResolvedValue({ ...claim, managed: true });
    api.acceptClaim.mockResolvedValue(undefined);
    render(<ClaimPage token="tok" />);
    expect(await screen.findByRole('heading', { name: 'Welcome, Jelle.' })).toBeInTheDocument();
    expect(screen.queryByLabelText('Password')).not.toBeInTheDocument();
    expect(screen.queryByLabelText('Repeat the password')).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Open Harbour' }));
    await waitFor(() => expect(api.acceptClaim).toHaveBeenCalledWith('tok', undefined));
    await waitFor(() => expect(navigate).toHaveBeenCalledWith({ to: '/onboarding' }));
  });

  it('is a calm message for a link that is used or expired', async () => {
    api.getClaim.mockRejectedValue(new ClientResponseError({ status: 404, response: { message: 'not found' } }));
    render(<ClaimPage token="gone" />);
    expect(await screen.findByRole('heading', { name: 'This link has done its job' })).toBeInTheDocument();
  });
});
