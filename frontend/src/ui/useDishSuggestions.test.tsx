/**
 * @file useDishSuggestions.test.tsx
 * @description The dish suggestions of Plan dinner: asked 200 ms after typing stops (once for a burst), at most 8, dropped when the text has moved on, nothing when the request fails or the editor does not need them, and a tap in the editor fills the dish. The server is stood in for.
 */
import { act, fireEvent, render, renderHook, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { MealForm } from './MealEditor';
import { useDishSuggestions } from './useDishSuggestions';

const api = vi.hoisted(() => ({ getDishes: vi.fn() }));
vi.mock('@/api/familyApi', () => ({ getDishes: api.getDishes }));
vi.mock('@/sync/dav/operations', () => ({ queueMeal: vi.fn(), queueMealDelete: vi.fn() }));

const soup = { dish: 'Pumpkin soup', last: '2026-10-20', times: 3 };

beforeEach(() => {
  vi.useFakeTimers();
  api.getDishes.mockReset();
  api.getDishes.mockResolvedValue([soup]);
});
afterEach(() => vi.useRealTimers());

describe('useDishSuggestions', () => {
  it('waits 200 ms after typing stops and asks once for a burst, at most 8', async () => {
    const { result, rerender } = renderHook(({ text }) => useDishSuggestions(text), { initialProps: { text: 'P' } });
    rerender({ text: 'Pu' });
    rerender({ text: 'Pum' });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(199);
    });
    expect(api.getDishes).not.toHaveBeenCalled();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2);
    });
    expect(api.getDishes).toHaveBeenCalledTimes(1);
    expect(api.getDishes).toHaveBeenCalledWith('Pum', 8);
    expect(result.current).toEqual([soup]);
  });

  it('shows nothing for text the answer is not for, and nothing when the request fails', async () => {
    const { result, rerender } = renderHook(({ text }) => useDishSuggestions(text), { initialProps: { text: 'Pum' } });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(250);
    });
    expect(result.current).toEqual([soup]);
    rerender({ text: 'Pumpk' });
    expect(result.current).toEqual([]);
    api.getDishes.mockRejectedValue(new Error('offline'));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(250);
    });
    expect(result.current).toEqual([]);
  });

  it('does not ask when disabled', async () => {
    renderHook(() => useDishSuggestions('Pum', false));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(500);
    });
    expect(api.getDishes).not.toHaveBeenCalled();
  });
});

describe('the meal editor', () => {
  it('offers the suggestion under the dish field and fills the dish when tapped', async () => {
    render(<MealForm date="2026-11-14" meal={undefined} people={[]} onClose={vi.fn()} />);
    fireEvent.change(screen.getByLabelText('Dish'), { target: { value: 'Pum' } });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(250);
    });
    fireEvent.click(screen.getByRole('button', { name: 'Pumpkin soup' }));
    expect(screen.getByLabelText('Dish')).toHaveValue('Pumpkin soup');
    // The dish is now the whole text, so it is not offered again.
    expect(screen.queryByRole('list', { name: 'Suggested dishes' })).not.toBeInTheDocument();
  });
});
