/**
 * @file LoadState.test.tsx
 * @description The one loading and failure state: placeholders while loading, what could not be loaded with Try again after a failure, and the offline words while there is no connection.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useSyncStore } from '@/stores/syncStore';
import { LoadState } from './LoadState';

const props = { label: 'Loading the week', message: 'The week could not be loaded.', offline: 'Not on this device yet. This week comes when you are back online.' };

afterEach(() => useSyncStore.setState({ isOnline: true }));

describe('LoadState', () => {
  it('stands in with placeholders while loading', () => {
    render(<LoadState failed={false} onRetry={vi.fn()} {...props} />);
    expect(screen.getByRole('status', { name: 'Loading the week' })).toHaveAttribute('aria-busy', 'true');
    expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull();
  });

  it('says what failed and asks again', () => {
    const onRetry = vi.fn();
    render(<LoadState failed onRetry={onRetry} {...props} />);
    expect(screen.getByRole('alert')).toHaveTextContent('The week could not be loaded.');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it('says it is not on this device yet while offline', () => {
    useSyncStore.setState({ isOnline: false });
    render(<LoadState failed onRetry={vi.fn()} {...props} />);
    expect(screen.getByRole('alert')).toHaveTextContent('Not on this device yet.');
  });
});
