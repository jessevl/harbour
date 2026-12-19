/**
 * @file EventBlock.test.tsx
 * @description The block of an event for several people is gray with a dot for every person (no cap) and names them in its label; the car icon has its own accessible name; one person or nobody shows no dots. The title wraps over the height a tall block leaves, the dots (left) and the car (right) share a bottom row, and a short block keeps everything on the title line. A video call has a Join icon that opens it in a new tab and does not open the event; an unknown site has none.
 */
import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { buildH3Range, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import type { Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { EventBlock } from './EventBlock';

registerHarbourIcons();
const week = buildH3Range(H3_DEFAULT_PEOPLE);
const hues: Person['hue'][] = ['blue', 'orange', 'teal', 'purple', 'pink', 'yellow', 'green', 'brown'];
const people: Person[] = hues.map((hue, i) => ({ id: `p${i}`, name: `Person${i}`, initial: String(i), hue, role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' }));
const base = week.instances.find((i) => i.summary === 'Dentist') as Instance;

function block(instance: Partial<Instance>, height = 90) {
  const merged: Instance = { ...base, ...instance };
  render(<EventBlock placed={{ instance: merged, top: 0, height, column: 0, columns: 1 }} people={people} selected={false} onOpen={vi.fn()} />);
  return screen.getByTestId('event-block');
}

describe('EventBlock', () => {
  it('says what the Agenda says for an event over several days, on each day', () => {
    const trip: Partial<Instance> = { summary: 'Trip', allDay: false, start: '2026-11-10T18:00:00', end: '2026-11-12T16:00:00' };
    const times = (day: string) => {
      const { unmount } = render(<EventBlock placed={{ instance: { ...base, ...trip }, top: 0, height: 90, column: 0, columns: 1 }} day={day} people={people} selected={false} onOpen={vi.fn()} />);
      const label = screen.getByTestId('event-block').getAttribute('aria-label');
      unmount();
      return label;
    };
    expect(times('2026-11-10')).toContain('Trip, from 18:00');
    expect(times('2026-11-11')).toContain('Trip, All day');
    expect(times('2026-11-12')).toContain('Trip, until 16:00');
  });

  it('shows a dot for every one of eight people and lists them in its label', () => {
    const el = block({ for: people.map((p) => p.id), hue: 'gray' });
    expect(within(el).getAllByTestId('person-dots')).toHaveLength(1);
    expect(el.querySelectorAll('[data-dot]')).toHaveLength(8);
    expect(el.getAttribute('aria-label')).toContain('for Person0, Person1, Person2, Person3, Person4, Person5, Person6 and Person7');
  });

  it('puts the dots at the end of the title line in a short block and in a one-line block', () => {
    for (const height of [36, 22]) {
      const el = block({ for: ['p0', 'p1', 'p2'], hue: 'gray' }, height);
      expect(el.querySelectorAll('[data-dot]')).toHaveLength(3);
      document.body.innerHTML = '';
    }
  });

  it('shows no dots for one person or for nobody', () => {
    expect(block({ for: ['p0'], hue: 'blue' }).querySelectorAll('[data-dot]')).toHaveLength(0);
    document.body.innerHTML = '';
    expect(block({ for: [], hue: 'gray' }).querySelectorAll('[data-dot]')).toHaveLength(0);
  });

  it('lets the title wrap in a tall block and clamps it to the lines the height leaves', () => {
    const el = block({ summary: 'A long title that needs more than one line to be read in full', for: [], car: false }, 150);
    const title = within(el).getByRole('button');
    expect(title.style.webkitLineClamp).toBe('7');
    document.body.innerHTML = '';
    expect(within(block({ summary: 'Short', for: [] }, 50)).getByRole('button').style.webkitLineClamp).toBe('1');
  });

  it('puts the dots on the left and the car on the right of a bottom row when the block is tall enough', () => {
    const el = block({ for: ['p0', 'p1'], hue: 'gray', car: true }, 90);
    const row = within(el).getByTestId('block-bottom');
    expect(row.querySelectorAll('[data-dot]')).toHaveLength(2);
    expect(row.lastElementChild).toBe(within(row).getByRole('img', { name: 'Needs the car' }));
    expect(row.firstElementChild?.querySelector('[data-testid="person-dots"]')).not.toBeNull();
    expect(el.getAttribute('aria-label')).toContain('for Person0 and Person1');
  });

  it('keeps the dots and the car on the title line in a short block', () => {
    for (const height of [22, 50]) {
      const el = block({ for: ['p0', 'p1'], hue: 'gray', car: true }, height);
      expect(within(el).queryByTestId('block-bottom')).toBeNull();
      expect(within(el).getByRole('img', { name: 'Needs the car' })).toBeInTheDocument();
      expect(el.querySelectorAll('[data-dot]')).toHaveLength(2);
      document.body.innerHTML = '';
    }
  });

  it('names the car icon', () => {
    const el = block({ car: true, for: ['p0'] });
    expect(within(el).getByRole('img', { name: 'Needs the car' })).toBeInTheDocument();
    document.body.innerHTML = '';
    expect(within(block({ car: false })).queryByRole('img', { name: 'Needs the car' })).toBeNull();
  });

  it('opens its menu with Shift+F10 and the right click when it has one, and the browser keeps its own menu without', () => {
    const menu = vi.fn(() => [{ id: 'open', label: 'Open', onClick: vi.fn() }]);
    const merged: Instance = { ...base };
    const { unmount } = render(<EventBlock placed={{ instance: merged, top: 0, height: 90, column: 0, columns: 1 }} people={people} selected={false} onOpen={vi.fn()} menu={menu} />);
    fireEvent.keyDown(screen.getByRole('button', { name: base.summary }), { key: 'F10', shiftKey: true });
    expect(screen.getByRole('menu', { name: 'Actions for ' + base.summary })).toBeInTheDocument();
    fireEvent.keyDown(screen.getByRole('menuitem', { name: 'Open' }), { key: 'Escape' });
    unmount();
    render(<EventBlock placed={{ instance: merged, top: 0, height: 90, column: 0, columns: 1 }} people={people} selected={false} onOpen={vi.fn()} />);
    expect(fireEvent.contextMenu(screen.getByTestId('event-block'))).toBe(true);
    expect(screen.queryByRole('menu')).toBeNull();
  });
});

describe('a video call on a block', () => {
  it('has a Join icon that opens the call in a new tab without opening the event', () => {
    const onOpen = vi.fn();
    render(<EventBlock placed={{ instance: { ...base, video: 'https://acme.zoom.us/j/42' }, top: 0, height: 90, column: 0, columns: 1 }} people={people} selected={false} onOpen={onOpen} />);
    const join = screen.getByRole('link', { name: 'Join the Zoom call' });
    expect(join.getAttribute('href')).toBe('https://acme.zoom.us/j/42');
    expect(join.getAttribute('target')).toBe('_blank');
    expect(join.getAttribute('rel')).toBe('noopener noreferrer');
    fireEvent.click(join);
    expect(onOpen).not.toHaveBeenCalled();
  });

  it('shows no Join for an address on an unknown site', () => {
    block({ video: 'https://example.org/call' });
    expect(screen.queryByTestId('video-join-icon')).toBeNull();
  });
});
