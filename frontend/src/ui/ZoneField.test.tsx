/**
 * @file ZoneField.test.tsx
 * @description Picking a zone by city or country name from the short list.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { ZoneField } from './ZoneField';

describe('ZoneField', () => {
  it('finds New York by its city, shows its offset and picks it with Enter', () => {
    const onPick = vi.fn();
    render(<ZoneField label="Time zone" value="Europe/Amsterdam" onPick={onPick} />);
    const input = screen.getByRole('combobox', { name: 'Time zone' });
    fireEvent.change(input, { target: { value: 'New York' } });
    expect(screen.getByRole('option', { name: /New York · UTC/ })).toBeInTheDocument();
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(onPick).toHaveBeenCalledWith('America/New_York');
  });
  it('finds a zone by country and picks it with a click', () => {
    const onPick = vi.fn();
    render(<ZoneField label="Time zone" value="" onPick={onPick} />);
    fireEvent.change(screen.getByRole('combobox', { name: 'Time zone' }), { target: { value: 'Japan' } });
    fireEvent.click(screen.getByRole('button', { name: /Tokyo/ }));
    expect(onPick).toHaveBeenCalledWith('Asia/Tokyo');
  });
  it('picks nothing for words that are no place', () => {
    const onPick = vi.fn();
    render(<ZoneField label="Time zone" value="" onPick={onPick} />);
    const input = screen.getByRole('combobox', { name: 'Time zone' });
    fireEvent.change(input, { target: { value: 'qqqxz' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(onPick).not.toHaveBeenCalled();
  });
});
