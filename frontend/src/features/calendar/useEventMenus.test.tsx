/**
 * @file useEventMenus.test.tsx
 * @description The menu's Ask {helper} on a drop-off says what happened, as the panel does: "Asked Oma, waiting for an answer" in a toast once the ask is sent (and the care week is read again), and what went wrong when it was not, without an unhandled rejection.
 */
import { renderHook, waitFor } from '@testing-library/react';
import { ClientResponseError } from 'pocketbase';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useToastStore } from '@frameer/components';
import type { Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { useCareStore } from '@/stores/careStore';
import { useEventMenus } from './useEventMenus';

const helper = vi.hoisted(() => ({ askHandoff: vi.fn() }));
vi.mock('@/api/helperApi', () => helper);
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => vi.fn() }));

const person = (id: string, name: string, role: Person['role']): Person => ({ id, name, initial: name.charAt(0), hue: 'blue', role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const people = [person('j', 'Jelle', 'adult'), person('o', 'Oma', 'contact')];
const drop = { key: 'k', object: 'o1', collection: 'c', recurrenceId: null, start: '2026-11-11T08:15:00+01:00', end: '2026-11-11T08:30:00+01:00', summary: 'Drop-off', for: ['j'], car: false, readOnly: false, handoff: 'drop', plan: { children: ['n'], legs: ['r:1:2026-11-11:drop'] } } as unknown as Instance;

const askOma = () => {
  const { result } = renderHook(() => useEventMenus({ objects: [], collections: [], people, me: 'j', onOpen: vi.fn() }));
  result.current.menuFor(drop).find((i) => i.id === 'who')?.choices?.onToggle('o');
};

beforeEach(() => {
  useToastStore.setState({ toasts: [] });
  helper.askHandoff.mockReset();
});

describe('useEventMenus: Ask a helper', () => {
  it('says the ask went out and reads the care week again', async () => {
    const refresh = vi.fn();
    useCareStore.setState({ refresh });
    helper.askHandoff.mockResolvedValue(undefined);
    askOma();
    await waitFor(() => expect(useToastStore.getState().toasts.at(-1)?.message).toBe('Asked Oma, waiting for an answer'));
    expect(helper.askHandoff).toHaveBeenCalledWith(['o'], ['r:1:2026-11-11:drop']);
    expect(refresh).toHaveBeenCalled();
  });

  it('says when the ask was not sent', async () => {
    helper.askHandoff.mockRejectedValue(new ClientResponseError({ url: '/api/care/asks', status: 500, response: { message: 'boom' } }));
    askOma();
    await waitFor(() => expect(useToastStore.getState().toasts.at(-1)).toMatchObject({ type: 'error', message: 'The ask to Oma was not sent. Something went wrong on the server. Try again in a moment.' }));
  });
});
