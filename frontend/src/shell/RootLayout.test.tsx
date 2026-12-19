/**
 * @file RootLayout.test.tsx
 * @description The root layout: the e-mailed answer page opens without a session. A sign-in on the start page opens onboarding while it is in progress (a new admin, an invited adult), and a sign-in on another page stays there.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { RouterProvider, createMemoryHistory } from '@tanstack/react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { createAppRouter } from '@/router';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';

const api = vi.hoisted(() => ({
  getConfig: vi.fn(),
  isAuthenticated: vi.fn(() => true),
  getHousehold: vi.fn(),
  subscribeHousehold: vi.fn(() => Promise.resolve(() => Promise.resolve())),
  onAuthChange: vi.fn(() => () => undefined),
  onAuthError: vi.fn(() => () => undefined),
  setKeepSignedIn: vi.fn(),
  authWithPassword: vi.fn<(email: string, password: string) => Promise<{ record: { id: string; name: string; email: string } }>>(() => Promise.resolve({ record: { id: 'u1', name: 'Jelle', email: 'jelle@harbour.test' } })),
  pb: {
    authStore: { record: { id: 'u1', name: 'Rie', email: 'rie@harbour.test' }, clear: vi.fn(), isValid: true },
    collection: () => ({
      authRefresh: () => Promise.resolve({ record: { id: 'u1', name: 'Rie', email: 'rie@harbour.test' } }),
      authWithPassword: (email: string, password: string) => api.authWithPassword(email, password),
    }),
  },
}));
const onboarding = vi.hoisted(() => ({ held: vi.fn(() => null as unknown), load: vi.fn(() => new Promise(() => undefined)) }));
const helper = vi.hoisted(() => ({
  getAnswerQuestion: vi.fn(),
}));

vi.mock('@/api', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/api')>()), ...api }));
vi.mock('@/api/onboardingApi', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/api/onboardingApi')>()), heldOnboarding: onboarding.held, loadOnboarding: onboarding.load }));
vi.mock('@/api/helperApi', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/api/helperApi')>()), ...helper }));
vi.mock('@/pictures', () => ({ SectionPicture: ({ section }: { section: string }) => <span data-testid={`picture-${section}`} /> }));

const person = (id: string, name: string, role: string) => ({ id, name, initial: name.charAt(0), hue: 'blue', role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const household = (role: string) => ({ id: 'h1', name: 'The Verbeek home', timeZone: 'Europe/Amsterdam', people: [person('u1', 'Jelle', role), person('u2', 'Mila', 'adult')] });

function renderAt(path: string) {
  const router = createAppRouter(createMemoryHistory({ initialEntries: [path] }));
  return { router, ...render(<RouterProvider router={router} />) };
}

beforeEach(() => {
  registerHarbourIcons();
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({ matches: false, media: query, addEventListener: vi.fn(), removeEventListener: vi.fn() }));
  useAuthStore.setState({ phase: 'starting', me: null, errorMessage: null, sessionExpired: false });
  useHouseholdStore.getState().stop();
  api.getConfig.mockResolvedValue({ version: 'test', serverName: 'harbour.test', needsSetup: false, fake: true, davUrl: '', publicUrl: '', contact: '' });
  api.isAuthenticated.mockReturnValue(true);
});

describe('the answer page', () => {
  it('opens the answer page without a session and says a spent link is spent', async () => {
    api.isAuthenticated.mockReturnValue(false);
    helper.getAnswerQuestion.mockResolvedValue(null);
    renderAt('/answer/abc?a=yes');
    expect(await screen.findByRole('heading', { name: 'This question is already answered' })).toBeInTheDocument();
  });

  it('shows the question of an unspent link with the asked button marked', async () => {
    api.isAuthenticated.mockReturnValue(false);
    helper.getAnswerQuestion.mockResolvedValue({ text: 'Can you take Nina and Tim on Friday 20 November?', from: 'Jelle', state: 'asked', answers: ['yes', 'no'] });
    renderAt('/answer/abc?a=yes');
    expect(await screen.findByText('Can you take Nina and Tim on Friday 20 November?')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Yes' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'I can’t' })).toBeEnabled();
  });
});

describe('signing in', () => {
  async function signIn(path: string) {
    api.isAuthenticated.mockReturnValue(false);
    api.getHousehold.mockResolvedValue(household('adult'));
    const rendered = renderAt(path);
    fireEvent.change(await screen.findByLabelText('Email address'), { target: { value: 'jelle@harbour.test' } });
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'a long enough password' } });
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => expect(useAuthStore.getState().phase).toBe('ready'));
    return rendered;
  }

  it('opens onboarding on the start page while it is in progress', async () => {
    onboarding.held.mockReturnValue({ step: 'welcome', status: 'in-progress', choices: {} });
    const { router } = await signIn('/calendar');
    await waitFor(() => expect(router.state.location.pathname).toBe('/onboarding'));
  });

  it('stays on the calendar once onboarding was put off, and on another page always', async () => {
    onboarding.held.mockReturnValue({ step: 'email', status: 'later', choices: {} });
    const first = await signIn('/calendar');
    expect(first.router.state.location.pathname).toBe('/calendar');
    first.unmount();
    useAuthStore.setState({ phase: 'starting', me: null });
    onboarding.held.mockReturnValue({ step: 'welcome', status: 'in-progress', choices: {} });
    const second = await signIn('/contacts');
    expect(second.router.state.location.pathname).toBe('/contacts');
  });
});
