/**
 * @file MealEditor.test.tsx
 * @description The dinner editor's choices: Anyone and No cooking are one or the other (turning one on turns the other off), No cooking hides the dish and saves none, and Clear dinner deletes with an Undo toast that plans the same dinner again.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useToastStore } from '@frameer/components';
import type { Meal } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { MealForm } from './MealEditor';

const queued = vi.hoisted(() => ({ queueMeal: vi.fn(() => Promise.resolve()), queueMealDelete: vi.fn(() => Promise.resolve()) }));
vi.mock('@/sync/dav/operations', () => queued);
vi.mock('./useDishSuggestions', () => ({ useDishSuggestions: () => [] }));

const people: Person[] = [{ id: 'j', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' }];
const meal: Meal = { id: 'm1', date: '2026-11-12', dish: 'Soup', cook: 'j', verb: 'cooks', anyone: false, noCooking: false, reason: '' };

beforeEach(() => {
  vi.clearAllMocks();
  useToastStore.setState({ toasts: [] });
});

describe('MealForm', () => {
  it('keeps Anyone and No cooking apart, and No cooking has no dish', async () => {
    const onClose = vi.fn();
    render(<MealForm date="2026-11-12" meal={undefined} people={people} onClose={onClose} />);
    fireEvent.change(screen.getByLabelText('Dish'), { target: { value: 'Pizza' } });
    const anyone = screen.getByRole('switch', { name: 'Anyone' });
    const noCooking = screen.getByRole('switch', { name: 'No cooking' });
    fireEvent.click(anyone);
    expect(anyone).toHaveAttribute('aria-checked', 'true');
    fireEvent.click(noCooking);
    expect(noCooking).toHaveAttribute('aria-checked', 'true');
    expect(anyone).toHaveAttribute('aria-checked', 'false');
    expect(screen.queryByLabelText('Dish')).toBeNull();
    fireEvent.click(anyone);
    expect(noCooking).toHaveAttribute('aria-checked', 'false');
    expect(screen.getByLabelText('Dish')).toHaveValue('Pizza');
    fireEvent.click(noCooking);
    fireEvent.change(screen.getByLabelText('Why'), { target: { value: 'At Oma’s' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save dinner' }));
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(queued.queueMeal).toHaveBeenCalledWith({ date: '2026-11-12', dish: '', cook: '', verb: 'cooks', anyone: false, noCooking: true, reason: 'At Oma’s' }, undefined);
  });

  it('clears the dinner with an Undo that plans it again', async () => {
    const onClose = vi.fn();
    render(<MealForm date="2026-11-12" meal={meal} people={people} onClose={onClose} />);
    fireEvent.click(screen.getByRole('button', { name: 'Clear dinner' }));
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(queued.queueMealDelete).toHaveBeenCalledWith('m1');
    const toast = useToastStore.getState().toasts.at(-1);
    expect(toast?.message).toBe('Dinner on Thu 12 Nov cleared');
    act(() => toast?.onUndo?.());
    expect(queued.queueMeal).toHaveBeenCalledWith({ date: '2026-11-12', dish: 'Soup', cook: 'j', verb: 'cooks', anyone: false, noCooking: false, reason: '' });
  });
});
