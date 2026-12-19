/**
 * @file allDayItem.test.tsx
 * @description An all-day event's chip is in the event's colour with a dot per person and the car mark (the clash mark when another needs the car), and opens; a birthday stays a quiet chip that does not open. The chip of an open event is gray with "Who?" (looks.allDayItem).
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { buildH3Range, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { AllDayChip } from '@/ui/AllDayChip';
import { allDayItem } from './looks';

registerHarbourIcons();
const person = (id: string, name: string): Person => ({ id, name, initial: name.slice(0, 1), hue: 'green', role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const people = [person('j', 'Jelle'), person('m', 'Mila')];
const trip: Instance = { ...(buildH3Range(H3_DEFAULT_PEOPLE).instances[0] as Instance), key: 'trip', summary: 'Trip', allDay: true, for: ['j', 'm'], hue: 'gray', car: true };

describe('AllDayChip', () => {
  it('draws an event in its colour with its people and the car, and opens it', () => {
    const onOpen = vi.fn();
    render(<AllDayChip item={allDayItem({ ...trip, for: ['j'], hue: 'green' }, { kind: 'yours', clash: true }, people, onOpen, undefined)} />);
    const chip = screen.getByRole('button', { name: /Trip/ });
    expect(chip.getAttribute('style')).toContain('var(--hue-green-fill)');
    expect(screen.getByRole('img', { name: 'Needs the car, and so does another event then' })).toBeInTheDocument();
    fireEvent.click(chip);
    expect(onOpen).toHaveBeenCalled();
  });

  it('carries a dot per person for an event for two or more', () => {
    render(<AllDayChip item={allDayItem(trip, { kind: 'yours', clash: false }, people, vi.fn(), undefined)} />);
    expect(screen.getByRole('button', { name: /Trip.*for Jelle and Mila/ })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Needs the car' })).toBeInTheDocument();
  });

  it('is gray with "Who?" for an open event, and quiet without a button for a birthday', () => {
    const open = allDayItem({ ...trip, hue: 'green' }, { kind: 'open', clash: false }, people, vi.fn(), undefined);
    expect(open).toMatchObject({ label: 'Trip · Who?', hue: 'gray', dots: [] });
    render(<AllDayChip item={{ key: 'b', label: 'Opa’s birthday' }} />);
    expect(screen.getByText('Opa’s birthday')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /birthday/ })).toBeNull();
  });
});
