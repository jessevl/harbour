/**
 * @file SwapForm.test.tsx
 * @description Swap this day as a form with two hosts: in the side panel (wide, Back arrow, the days to swap to) and as a dialog; choosing a day swaps through the care API and closes; a clash asks before replacing.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CareBlock } from '@/api/careTypes';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useStageStore } from '@frameer/shell/parts';
import { SwapForm } from './SwapForm';

const api = vi.hoisted(() => ({ swapDay: vi.fn(async () => undefined), getDay: vi.fn(async () => ({ blocks: [] })), getWeek: vi.fn(async () => ({ status: 'notModified' })) }));
vi.mock('@/api/careApi', async (original) => ({ ...(await original<object>()), ...api }));
vi.mock('@frameer/shell/useShellMode', () => ({ useIsMobile: () => false }));

const block = { key: '2026-11-11/nina/0800', child: 'nina', rule: 'r1', kind: 'day', people: [], from: '08:00', to: '18:00' } as unknown as CareBlock;
const props = { block, childName: 'Nina', date: '2026-11-11', days: ['2026-11-10', '2026-11-11', '2026-11-12'], people: [] };

beforeEach(() => {
  registerHarbourIcons();
  api.swapDay.mockClear();
  useStageStore.setState({ panelTarget: document.body.appendChild(document.createElement('div')), panelTitle: null, panelWide: false });
});

describe('SwapForm', () => {
  it('fills the wide side panel with a Back arrow when its host is the panel', () => {
    render(<SwapForm {...props} onClose={() => undefined} host="panel" />);
    expect(useStageStore.getState().panelTitle).toBe('Swap Wed 11 Nov');
    expect(useStageStore.getState().panelWide).toBe(true);
    expect(useStageStore.getState().panelBack).not.toBeNull();
    expect(screen.getByRole('list', { name: 'Days to swap to' })).toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('is a dialog by default', () => {
    render(<SwapForm {...props} onClose={() => undefined} />);
    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(useStageStore.getState().panelTitle).toBeNull();
  });

  it('marks the days it was refused for, says why under them and gives them the focus', async () => {
    const { ClientResponseError } = await import('pocketbase');
    api.swapDay.mockRejectedValueOnce(new ClientResponseError({ status: 400, response: { message: 'x', data: { fields: { to: 'bad' } } } }));
    render(<SwapForm {...props} onClose={() => undefined} host="panel" />);
    fireEvent.click(screen.getByRole('button', { name: /Thursday|12 November/ }));
    const group = await screen.findByRole('group', { name: 'Days to swap to' });
    expect(screen.getByText('Choose another care day of this week.')).toBeInTheDocument();
    expect(group).toHaveAttribute('aria-description', 'Choose another care day of this week.');
    await waitFor(() => expect(group).toHaveFocus());
  });

  it('swaps to the day chosen and closes', async () => {
    const onClose = vi.fn();
    render(<SwapForm {...props} onClose={onClose} host="panel" />);
    fireEvent.click(screen.getByRole('button', { name: /Thursday|12 November/ }));
    await waitFor(() => expect(api.swapDay).toHaveBeenCalledWith({ child: 'nina', rule: 'r1', from: '2026-11-11', to: '2026-11-12' }));
    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });
});
