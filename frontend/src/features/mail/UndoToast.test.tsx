/**
 * @file UndoToast.test.tsx
 * @description The shell's Undo toast: shown once per toast for the time its Undo has left, never again with a fresh countdown when a screen mounts it again, not at all once the time is nearly gone, and taken away when the store ends it.
 */
import { act, render } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useUndoToastStore } from '@/stores/undoToastStore';
import { UndoToast } from './UndoToast';

const toast = vi.hoisted(() => ({ toastWithAction: vi.fn(() => 'pill'), removeToast: vi.fn() }));
vi.mock('@frameer/components', () => ({ toastWithAction: toast.toastWithAction, useToastStore: { getState: () => ({ removeToast: toast.removeToast }) } }));
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => vi.fn() }));
vi.mock('@/lib/useOpenDraft', () => ({ useOpenDraft: () => ({ open: vi.fn(), startNew: vi.fn() }) }));

const raise = (left: number) => useUndoToastStore.getState().show({ kind: 'sent', outbox: 'o1', draft: 'd1', text: 'Sent to Wil', until: Date.now() + left });

beforeEach(() => {
  vi.clearAllMocks();
  useUndoToastStore.setState({ toast: null });
});

describe('UndoToast', () => {
  it('shows a toast for the time its Undo has left, and once only', () => {
    raise(6000);
    const first = render(<UndoToast />);
    expect(toast.toastWithAction).toHaveBeenCalledTimes(1);
    const duration = (toast.toastWithAction.mock.calls[0] as unknown[] | undefined)?.[2] as { duration: number; variant: string } | undefined;
    // One toast style everywhere: the tinted one on the paper, not a dark pill.
    expect(duration?.variant).toBe('tinted');
    expect(duration?.duration).toBeGreaterThan(5000);
    expect(duration?.duration).toBeLessThanOrEqual(6000);
    first.unmount();
    render(<UndoToast />);
    expect(toast.toastWithAction).toHaveBeenCalledTimes(1);
  });

  it('shows nothing for a toast whose Undo is about to end', () => {
    raise(300);
    render(<UndoToast />);
    expect(toast.toastWithAction).not.toHaveBeenCalled();
  });

  it('takes the pill away when the store ends the toast', () => {
    const id = raise(8000);
    render(<UndoToast />);
    act(() => useUndoToastStore.getState().clear(id));
    expect(toast.removeToast).toHaveBeenCalledWith('pill');
  });
});
