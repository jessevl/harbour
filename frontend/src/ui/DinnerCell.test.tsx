/**
 * @file DinnerCell.test.tsx
 * @description A planned dinner opens its menu with Shift+F10 and the right click for an adult (Who cooks, No cooking, Clear), with Clear queueing the delete and a toast whose Undo plans the same dinner again; a kid's dinner has no button and no menu.
 * Used by: the test run.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Meal } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { useToastStore } from '@frameer/components';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { DinnerCell } from './DinnerCell';

registerHarbourIcons();

const queued = vi.hoisted(() => ({ queueMeal: vi.fn(), queueMealDelete: vi.fn() }));
vi.mock('@/sync/dav/operations', () => queued);

const people: Person[] = [{ id: 'j', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' }];
const meal: Meal = { id: 'm1', date: '2026-11-09', dish: 'Pasta pesto', cook: 'j', verb: 'cooks', anyone: false, noCooking: false, reason: '' };

describe('DinnerCell menu', () => {
  beforeEach(() => vi.clearAllMocks());

  it('opens with Shift+F10 on the dinner and clears it from the menu, with Undo', async () => {
    render(<DinnerCell date={meal.date} meal={meal} people={people} canEdit onEdit={vi.fn()} />);
    fireEvent.keyDown(screen.getByRole('button', { name: 'Dinner Pasta pesto, change' }), { key: 'F10', shiftKey: true });
    expect(screen.getByRole('menu', { name: /Actions for dinner/ })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('menuitem', { name: 'Clear' }));
    expect(queued.queueMealDelete).toHaveBeenCalledWith('m1');
    await vi.waitFor(() => expect(useToastStore.getState().toasts.at(-1)?.message).toBe('Dinner on Mon 9 Nov cleared'));
    useToastStore.getState().toasts.at(-1)?.onUndo?.();
    expect(queued.queueMeal).toHaveBeenCalledWith({ date: '2026-11-09', dish: 'Pasta pesto', cook: 'j', verb: 'cooks', anyone: false, noCooking: false, reason: '' });
  });

  it('opens with a right click and sets a cook from Who cooks', () => {
    render(<DinnerCell date={meal.date} meal={{ ...meal, cook: '' }} people={people} canEdit onEdit={vi.fn()} />);
    fireEvent.contextMenu(screen.getByRole('button', { name: 'Dinner Pasta pesto, change' }));
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'Jelle' }));
    expect(queued.queueMeal).toHaveBeenCalledWith(expect.objectContaining({ cook: 'j', anyone: false, noCooking: false }), expect.objectContaining({ id: 'm1' }));
  });

  it('gives a kid no menu', () => {
    render(<DinnerCell date={meal.date} meal={meal} people={people} canEdit={false} onEdit={vi.fn()} />);
    expect(screen.queryByRole('button')).toBeNull();
    fireEvent.contextMenu(screen.getByText('Pasta pesto'));
    expect(screen.queryByRole('menu')).toBeNull();
  });
});
