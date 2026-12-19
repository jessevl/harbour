/**
 * @file HandoffMarker.test.tsx
 * @description The handoff is a bar across the column with its words on it, in the colour of who does it (the child's, hatched, while nobody does), and the whole text in its label: several handoffs of one slot open a list on a press and open one handoff's panel from it; a single handoff opens its panel at once; the markers of a day come from its handoffs, apart from the events.
 */
import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import type { Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { groupHandoffs, handoffMarkers } from '@/lib/handoffGroups';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { HandoffMarker } from './HandoffMarker';
import { freeStretch } from './handoffBars';
import { hourPx } from './layout';

const at = (key: string, summary: string, handoff: 'drop' | null = 'drop') =>
  ({ key, summary, start: '2026-11-10T08:25:00+01:00', end: '2026-11-10T08:35:00+01:00', for: [], allDay: false, handoff }) as unknown as Instance;
registerHarbourIcons();
const DAY = '2026-11-10';

describe('HandoffMarker', () => {
  it('lists the handoffs of a slot on a press and opens the chosen one', () => {
    const { rest, groups } = groupHandoffs([at('a', 'Drop off Pip'), at('b', 'Drop off Nina and Tim')], DAY, []);
    const marker = handoffMarkers(rest, groups, DAY, [], () => false).markers[0];
    if (!marker) throw new Error('no marker');
    const onOpen = vi.fn();
    render(<HandoffMarker marker={marker} onOpen={onOpen} />);
    expect(screen.getByTestId('handoff-group')).toHaveAttribute('aria-label', expect.stringContaining('Drop-offs · Pip, Nina, Tim'));
    fireEvent.click(screen.getByTestId('handoff-group'));
    fireEvent.click(screen.getByRole('button', { name: /Drop off Nina and Tim/ }));
    expect(onOpen).toHaveBeenCalledWith('b');
  });

  it('opens a single handoff at once, and leaves events out of the markers', () => {
    const { rest, groups } = groupHandoffs([at('a', 'Drop off Pip'), at('m', 'Meeting', null)], DAY, []);
    const { markers, others } = handoffMarkers(rest, groups, DAY, [], () => true);
    expect(others.map((i) => i.key)).toEqual(['m']);
    const marker = markers[0];
    if (!marker) throw new Error('no marker');
    const onOpen = vi.fn();
    render(<HandoffMarker marker={marker} onOpen={onOpen} />);
    fireEvent.click(screen.getByTestId('handoff-marker'));
    expect(onOpen).toHaveBeenCalledWith('a');
    expect(screen.getByTestId('handoff-marker')).toHaveAttribute('aria-label', expect.stringContaining('nobody yet'));
  });

  const person = (id: string, name: string, hue: Person['hue'], role: Person['role']) => ({ id, name, initial: name[0], hue, role, admin: false }) as Person;
  const family = [person('j', 'Jelle', 'blue', 'adult'), person('n', 'Nina', 'pink', 'kid')];
  const planned = (forIds: string[]) => ({ ...at('p', 'Drop off Nina'), for: forIds, plan: { children: ['n'] } }) as Instance;
  const barOf = (instance: Instance, open: boolean) => {
    const marker = handoffMarkers([instance], [], DAY, family, () => open).markers[0];
    if (!marker) throw new Error('no marker');
    render(<HandoffMarker marker={marker} onOpen={() => undefined} />);
    return screen.getByTestId('handoff-marker');
  };

  it('is a bar in the colour of who does it, with their name on it', () => {
    const bar = barOf(planned(['j']), false);
    expect(bar).toHaveTextContent('Drop off Nina · Jelle');
    expect(bar.style.backgroundColor).toBe('var(--hue-blue-fill)');
    expect(bar.style.color).toBe('var(--hue-blue-ink)');
    expect(bar.style.backgroundImage).toBe('');
  });

  it('is hatched in the child’s colour while nobody does it', () => {
    const bar = barOf(planned([]), true);
    expect(bar).toHaveTextContent('Drop off Nina · Who?');
    expect(bar.style.backgroundColor).toBe('var(--hue-pink-fill)');
    expect(bar.style.backgroundImage).toContain('repeating-linear-gradient');
  });

  it('leaves an event the stretch between the bars over it for its words', () => {
    const marker = handoffMarkers([at('a', 'Drop off Pip')], [], DAY, [], () => false).markers[0];
    if (!marker) throw new Error('no marker');
    const h = hourPx();
    // An event from 08:25 starts its words under the bar.
    const covered = freeStretch([marker], (8 + 25 / 60) * h, h);
    expect(covered.under).toBeGreaterThanOrEqual(17);
    expect(covered.room).toBeCloseTo(h - covered.under, 5);
    // An event from 08:00 keeps its top, and its words stop where the bar starts.
    const before = freeStretch([marker], 8 * h, h);
    expect(before.under).toBe(0);
    expect(before.room).toBeCloseTo((25 / 60) * h + 1, 5);
    expect(freeStretch([marker], 9 * h, h)).toEqual({ under: 0, room: h });
  });
});
