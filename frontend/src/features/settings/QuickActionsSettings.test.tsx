/**
 * @file QuickActionsSettings.test.tsx
 * @description The quick actions editor: the tray's four slots and the phone's two swipes show the person's choice (the defaults until they choose); a slot is chosen, then a chip fills it and the choice is saved on the person (the ring follows the action into the first free slot); None empties a slot; the round arrow goes back to the defaults; a phone has only the swipes.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { QuickActionsSettings } from './QuickActionsSettings';

const store = vi.hoisted(() => ({ saveQuickActions: vi.fn(() => Promise.resolve()), choice: { hover: ['archive', 'read'], swipeRight: 'read', swipeLeft: 'archive' } }));
const phone = vi.hoisted(() => ({ on: false }));
vi.mock('@/stores/myQuickActions', () => ({ saveQuickActions: store.saveQuickActions, useQuickActions: () => store.choice }));
vi.mock('@frameer/shell/useShellMode', () => ({ useIsMobile: () => phone.on }));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => <span /> }));

const chip = (name: string) => screen.getByRole('button', { name: new RegExp(`^${name}$`) });

beforeEach(() => {
  vi.clearAllMocks();
  phone.on = false;
});

describe('Quick actions', () => {
  it('draws the tray and the swipes as the person has them', () => {
    render(<QuickActionsSettings />);
    expect(screen.getByRole('button', { name: 'Hover action 1: Archive' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: 'Hover action 2: Read' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Hover action 3: none' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Swipe right: Read' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Swipe left: Archive' })).toBeInTheDocument();
  });
  it('fills the chosen slot and saves the whole choice', () => {
    render(<QuickActionsSettings />);
    fireEvent.click(screen.getByRole('button', { name: 'Hover action 2: Read' }));
    fireEvent.click(chip('Star'));
    expect(store.saveQuickActions).toHaveBeenCalledWith({ hover: ['archive', 'star'], swipeRight: 'read', swipeLeft: 'archive' });
  });
  it('lands a pick in an empty slot past the end in the first free one, and the ring follows', () => {
    render(<QuickActionsSettings />);
    fireEvent.click(screen.getByRole('button', { name: 'Hover action 4: none' }));
    fireEvent.click(chip('Snooze'));
    expect(store.saveQuickActions).toHaveBeenCalledWith({ hover: ['archive', 'read', 'snooze'], swipeRight: 'read', swipeLeft: 'archive' });
    expect(screen.getByRole('button', { name: 'Hover action 3: none' })).toHaveAttribute('aria-pressed', 'true');
  });
  it('sets a swipe, and None leaves it still', () => {
    render(<QuickActionsSettings />);
    fireEvent.click(screen.getByRole('button', { name: 'Swipe left: Archive' }));
    fireEvent.click(chip('None'));
    expect(store.saveQuickActions).toHaveBeenCalledWith({ hover: ['archive', 'read'], swipeRight: 'read', swipeLeft: null });
  });
  it('goes back to the defaults', () => {
    render(<QuickActionsSettings />);
    fireEvent.click(screen.getByRole('button', { name: 'Back to the defaults' }));
    expect(store.saveQuickActions).toHaveBeenCalledWith(null);
  });
  it('shows a phone only the swipes, the right one chosen', () => {
    phone.on = true;
    render(<QuickActionsSettings />);
    expect(screen.queryByTestId('qa-hover')).toBeNull();
    expect(screen.getByRole('button', { name: 'Swipe right: Read' })).toHaveAttribute('aria-pressed', 'true');
  });
});
