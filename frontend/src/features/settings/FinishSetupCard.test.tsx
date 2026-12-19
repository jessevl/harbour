/**
 * @file FinishSetupCard.test.tsx
 * @description Settings › Account offers "Finish setting up" while the person's onboarding is saved and not done, picks up at the saved place, and shows nothing once it is done or for a kid.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Person } from '@/api/types';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useOnboardingStore } from '@/stores/onboardingStore';
import { FinishSetupCard } from './FinishSetupCard';

const navigate = vi.hoisted(() => vi.fn());
vi.mock('@tanstack/react-router', async (importOriginal) => ({ ...(await importOriginal<typeof import('@tanstack/react-router')>()), useNavigate: () => navigate }));
vi.mock('@/api/onboardingApi', () => ({ loadOnboarding: vi.fn(), saveOnboarding: vi.fn(), heldOnboarding: () => null }));

const person = (role: Person['role']): Person => ({ id: 'p1', name: 'Mila', initial: 'M', hue: 'blue', role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });

function signInAs(role: Person['role']) {
  useAuthStore.setState({ phase: 'ready', me: { id: 'p1', email: '', name: 'Mila', initial: 'M' } });
  useHouseholdStore.setState({ household: { id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [person(role)] } as never });
}

beforeEach(() => {
  vi.clearAllMocks();
  signInAs('adult');
});

describe('Finish setting up', () => {
  it('picks up where "I’ll do this later" was said', () => {
    useOnboardingStore.setState({ known: { p1: { step: 'contacts', status: 'later', choices: {} } } });
    render(<FinishSetupCard />);
    expect(screen.getByRole('region', { name: 'Finish setting up' })).toHaveTextContent('Harbour kept your place.');
    fireEvent.click(screen.getByRole('button', { name: 'Pick up where I was' }));
    expect(navigate).toHaveBeenCalledWith({ to: '/onboarding' });
  });

  it('starts at the top when it was offered and not begun', () => {
    useOnboardingStore.setState({ known: { p1: { step: 'welcome', status: 'in-progress', choices: {} } } });
    render(<FinishSetupCard />);
    expect(screen.getByRole('button', { name: 'Start' })).toBeInTheDocument();
  });

  it('is not there once done, with nothing saved, or for a kid', () => {
    useOnboardingStore.setState({ known: { p1: { step: 'done', status: 'done', choices: {} } } });
    const { unmount } = render(<FinishSetupCard />);
    expect(screen.queryByTestId('finish-setup')).toBeNull();
    unmount();
    useOnboardingStore.setState({ known: { p1: null } });
    const second = render(<FinishSetupCard />);
    expect(screen.queryByTestId('finish-setup')).toBeNull();
    second.unmount();
    signInAs('kid');
    useOnboardingStore.setState({ known: { p1: { step: 'email', status: 'later', choices: {} } } });
    render(<FinishSetupCard />);
    expect(screen.queryByTestId('finish-setup')).toBeNull();
  });
});
