/**
 * @file OnboardingFlow.test.tsx
 * @description The flow around the cards: it resumes at the saved step with the saved choices (also after "I'll do this later"), saves each step with `PUT /api/me/onboarding` (never a password), "I'll do this later" saves status `later` and opens the calendar, a finished onboarding goes straight to the calendar, and a kid is sent there at once. While Microsoft is not set up the admin's way to set it up keeps the place and opens Settings › Connectors; a mail sign-in after a reload asks for the password again, and its "Change the address or password" opens the address screen.
 */
import { render, screen, waitFor, fireEvent } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { OnboardingFlow } from './OnboardingFlow';

const api = vi.hoisted(() => ({ load: vi.fn(), save: vi.fn(() => Promise.resolve()), apps: vi.fn(), createAccount: vi.fn() }));
const navigate = vi.hoisted(() => vi.fn());

vi.mock('@/api/onboardingApi', () => ({ loadOnboarding: api.load, saveOnboarding: api.save, heldOnboarding: () => null, lookUpAddress: vi.fn(() => new Promise(() => undefined)) }));
vi.mock('@/api/connectorsApi', () => ({ getApps: api.apps }));
vi.mock('@/api/mailApi', () => ({ createAccount: api.createAccount, signInFailure: () => null }));
vi.mock('@/pictures', () => ({ SectionPicture: () => <span /> }));
vi.mock('@/brand/HarbourMark', () => ({ HarbourMark: () => <span /> }));
vi.mock('@tanstack/react-router', async (importOriginal) => ({ ...(await importOriginal<typeof import('@tanstack/react-router')>()), useNavigate: () => navigate }));

const people = [
  { id: 'p0', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: true, email: 'j@x.org', hasSignIn: true, birthDate: '', schoolGroup: '' },
  { id: 'p1', name: 'Mila', initial: 'M', hue: 'orange', role: 'adult', admin: false, email: 'm@x.org', hasSignIn: true, birthDate: '', schoolGroup: '' },
  { id: 'p2', name: 'Nina', initial: 'N', hue: 'teal', role: 'kid', admin: false, email: 'n@x.org', hasSignIn: true, birthDate: '2017-03-02', schoolGroup: '5' },
];

function signInAs(id: string) {
  const me = people.find((p) => p.id === id);
  useAuthStore.setState({ phase: 'ready', me: { id, email: me?.email ?? '', name: me?.name ?? '', initial: me?.initial ?? '' } });
  useHouseholdStore.setState({ household: { id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people } as never });
}

const apps = (microsoft: boolean) => ({ returnUrl: 'https://home.example.org/api/connect/google/return', microsoft: { clientId: microsoft ? 'id' : '', set: microsoft }, google: { clientId: 'g', set: true } });

beforeEach(() => {
  vi.clearAllMocks();
  api.load.mockResolvedValue(null);
  api.apps.mockResolvedValue(apps(true));
  signInAs('p1');
});

describe('OnboardingFlow', () => {
  it('starts at the welcome card with the admin’s name, and saves each step it moves to', async () => {
    render(<OnboardingFlow returnedFlow="" />);
    expect(await screen.findByRole('heading', { level: 1, name: 'Welcome, Mila.' })).toBeInTheDocument();
    expect(screen.getByText(/Jelle set up Harbour for your family/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /Let.s start/ }));
    expect(await screen.findByRole('heading', { level: 1, name: 'Where is your email now?' })).toBeInTheDocument();
    expect(api.save).toHaveBeenCalledWith(expect.objectContaining({ step: 'email', status: 'in-progress' }));
  });

  it('resumes at the saved step with the saved choices', async () => {
    api.load.mockResolvedValue({ step: 'calendar', status: 'in-progress', choices: { mail: 'outlook', calendar: ['same', 'link'] } });
    render(<OnboardingFlow returnedFlow="" />);
    expect(await screen.findByRole('heading', { level: 1, name: 'And your calendar?' })).toBeInTheDocument();
    expect(screen.getByRole('checkbox', { name: /The same Outlook account/ })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: /A link to a calendar/ })).toBeChecked();
  });

  it('saves "later" and opens the calendar from any card', async () => {
    api.load.mockResolvedValue({ step: 'contacts', status: 'in-progress', choices: { mail: 'outlook', calendar: ['same'] } });
    render(<OnboardingFlow returnedFlow="" />);
    fireEvent.click(await screen.findByRole('button', { name: /do this later/ }));
    expect(api.save).toHaveBeenCalledWith(expect.objectContaining({ step: 'contacts', status: 'later' }));
    expect(navigate).toHaveBeenCalledWith({ to: '/calendar' });
  });

  it('goes straight to the calendar when it is done, and for a kid', async () => {
    api.load.mockResolvedValue({ step: 'done', status: 'done', choices: {} });
    const { unmount } = render(<OnboardingFlow returnedFlow="" />);
    await waitFor(() => expect(navigate).toHaveBeenCalledWith({ to: '/calendar', replace: true }));
    unmount();
    navigate.mockClear();
    signInAs('p2');
    render(<OnboardingFlow returnedFlow="" />);
    await waitFor(() => expect(navigate).toHaveBeenCalledWith({ to: '/calendar', replace: true }));
    expect(api.load).toHaveBeenCalledTimes(1);
  });

  it('picks up again where "I’ll do this later" was said', async () => {
    api.load.mockResolvedValue({ step: 'contacts', status: 'later', choices: { mail: 'outlook', calendar: ['same'] } });
    render(<OnboardingFlow returnedFlow="" />);
    expect(await screen.findByRole('heading', { level: 1, name: 'And your contacts?' })).toBeInTheDocument();
  });

  it('lets the admin set Microsoft up, keeping the place', async () => {
    signInAs('p0');
    api.apps.mockResolvedValue(apps(false));
    api.load.mockResolvedValue({ step: 'email', status: 'in-progress', choices: {} });
    render(<OnboardingFlow returnedFlow="" />);
    fireEvent.click(await screen.findByRole('button', { name: 'Set up Microsoft now' }));
    expect(api.save).toHaveBeenCalledWith(expect.objectContaining({ step: 'email', status: 'later' }));
    expect(navigate).toHaveBeenCalledWith({ to: '/settings/$section', params: { section: 'connectors' } });
  });

  it('asks for the mail password again after a reload, and goes back to the address to change it', async () => {
    api.load.mockResolvedValue({ step: 'sign-in', status: 'in-progress', choices: { mail: 'other', address: 'mila@example.org', found: { provider: '', caldav: false, carddav: false }, calendar: ['harbour'], contacts: 'fresh' } });
    api.createAccount.mockResolvedValue({});
    render(<OnboardingFlow returnedFlow="" />);
    const field = await screen.findByLabelText('Password for this address');
    // Nothing is tried without a password.
    expect(api.createAccount).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Change the address or password' }));
    expect(await screen.findByRole('heading', { level: 1, name: 'What’s your email address?' })).toBeInTheDocument();
    expect(screen.getByLabelText('Email address')).toHaveValue('mila@example.org');
    expect(field).not.toBeInTheDocument();
  });

  it('does not ask Microsoft for a code once the admin has removed its app, and says so', async () => {
    api.apps.mockResolvedValue(apps(false));
    api.load.mockResolvedValue({ step: 'sign-in', status: 'in-progress', choices: { mail: 'outlook', calendar: ['same'], contacts: 'keep' } });
    render(<OnboardingFlow returnedFlow="" />);
    expect(await screen.findByText(/ask Jelle to add Microsoft under Settings › Connectors/)).toBeInTheDocument();
    expect(screen.queryByTestId('device-code')).toBeNull();
  });
});
