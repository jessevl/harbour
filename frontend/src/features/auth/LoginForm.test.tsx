/**
 * @file LoginForm.test.tsx
 * @description The sign-in form: it signs in with the e-mail lower-cased and the keep-me-signed-in choice, shows no way to sign up (people join by invitation), and has no forgot-password form: it says to ask the person who runs the server, by name when HARBOUR_CONTACT is set.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useAuthStore } from '@/stores/authStore';
import { useConfigStore } from '@/stores/configStore';
import { LoginForm } from './LoginForm';

const api = vi.hoisted(() => ({
  getConfig: vi.fn(() => Promise.resolve({ version: '0.0.1', serverName: 'harbour.test', needsSetup: false, fake: false, davUrl: '', publicUrl: '', contact: '' })),
  setKeepSignedIn: vi.fn(),
  authWithPassword: vi.fn(),
}));

vi.mock('@/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/api')>()),
  getConfig: api.getConfig,
  setKeepSignedIn: api.setKeepSignedIn,
  pb: { authStore: { record: null, clear: vi.fn() }, collection: () => ({ authWithPassword: api.authWithPassword }) },
}));
vi.mock('@/pictures', () => ({ SectionPicture: () => <span /> }));

beforeEach(() => {
  vi.clearAllMocks();
  useAuthStore.setState({ phase: 'signed-out', me: null, error: null, isLoading: false });
});

describe('LoginForm', () => {
  it('signs in and opens the app', async () => {
    api.authWithPassword.mockResolvedValue({ record: { id: 'u1', name: 'Jelle', email: 'jelle@harbour.test' } });
    render(<LoginForm />);
    fireEvent.change(screen.getByLabelText('Email address'), { target: { value: ' Jelle@Harbour.test ' } });
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'harbour-dev-only' } });
    fireEvent.click(screen.getByLabelText('Keep me signed in'));
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => expect(api.authWithPassword).toHaveBeenCalledWith('jelle@harbour.test', 'harbour-dev-only'));
    expect(api.setKeepSignedIn).toHaveBeenCalledWith(false);
    await waitFor(() => expect(useAuthStore.getState().phase).toBe('ready'));
  });

  it('has no sign-up and says people join by invitation', () => {
    render(<LoginForm />);
    expect(screen.queryByText(/create an account/i)).not.toBeInTheDocument();
    expect(screen.getByText(/invitation link/)).toBeInTheDocument();
  });

  it('has no password reset by e-mail and says to ask whoever runs the server', () => {
    render(<LoginForm />);
    expect(screen.queryByRole('button', { name: /forgot password/i })).not.toBeInTheDocument();
    expect(screen.queryByText(/reset link/i)).not.toBeInTheDocument();
    expect(screen.getByText('Forgot your password? Ask the person who runs this server to reset it.')).toBeInTheDocument();
  });

  it('names whoever runs the server when HARBOUR_CONTACT is set', () => {
    useConfigStore.setState((state) => ({ config: { ...state.config, contact: 'Jelle, jelle@example.org' } }));
    render(<LoginForm />);
    expect(screen.getByText('Forgot your password? Ask the person who runs this server (Jelle, jelle@example.org) to reset it.')).toBeInTheDocument();
    useConfigStore.setState((state) => ({ config: { ...state.config, contact: '' } }));
  });

  it('names the server in the status chip', async () => {
    render(<LoginForm />);
    expect(await screen.findByTestId('server-status')).toHaveTextContent('harbour.test · online · v0.0.1');
  });
});
