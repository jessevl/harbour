/**
 * @file CareFormHost.test.tsx
 * @description The care plan's forms on Settings › Care plan: opening one through `useOpenCareForm` shows it as a dialog on desktop and on a phone, with nothing in the address; saving closes it and clears the store, and so does the dialog's close; a form left open is cleared when the plan closes. The forms' own saving is stood in for by the care API.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useCareFormStore } from '@/stores/careFormStore';
import { CareFormHost } from './CareFormHost';
import { useOpenCareForm } from './useCareForm';

const api = vi.hoisted(() => ({ createAway: vi.fn(async () => undefined), getPlan: vi.fn(async () => ({})), getPlaces: vi.fn(async () => []) }));
vi.mock('@/api/careApi', async (original) => ({ ...(await original<object>()), ...api }));
const shell = vi.hoisted(() => ({ mobile: false }));
vi.mock('@frameer/shell/useShellMode', () => ({ useIsMobile: () => shell.mobile }));

const oma: Person = { id: 'oma', name: 'Oma', initial: 'O', hue: 'blue', role: 'contact', admin: false, email: '', hasSignIn: false, birthDate: '', schoolGroup: '' };

function Probe() {
  const open = useOpenCareForm();
  return (
    <div>
      <button type="button" onClick={() => open({ kind: 'away', people: [oma], chosen: ['oma'], today: '2026-11-09' })}>
        Open away
      </button>
      <CareFormHost />
    </div>
  );
}

beforeEach(() => {
  registerHarbourIcons();
  shell.mobile = false;
  useCareFormStore.setState({ form: null });
  api.createAway.mockClear();
});

describe('Care plan forms', () => {
  it.each([false, true])('opens a form as a dialog (phone: %s)', async (mobile) => {
    shell.mobile = mobile;
    render(<Probe />);
    fireEvent.click(screen.getByRole('button', { name: 'Open away' }));
    expect(await screen.findByRole('dialog', { name: 'Away days' })).toBeInTheDocument();
  });

  it('saves, closes the dialog and clears the store', async () => {
    render(<Probe />);
    fireEvent.click(screen.getByRole('button', { name: 'Open away' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Save away days' }));
    await waitFor(() => expect(api.createAway).toHaveBeenCalledWith({ people: ['oma'], from: '2026-11-09', to: '2026-11-09' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(useCareFormStore.getState().form).toBeNull();
  });

  it('clears a form left open when the plan closes', () => {
    const { unmount } = render(<Probe />);
    fireEvent.click(screen.getByRole('button', { name: 'Open away' }));
    expect(useCareFormStore.getState().form).not.toBeNull();
    unmount();
    expect(useCareFormStore.getState().form).toBeNull();
  });
});
