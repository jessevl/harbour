/**
 * @file CareRow.test.tsx
 * @description The Care rows drawn as the Dinner row: a row per child with the first name in the gutter and a group "Care of Nina", a child without care in the shown days has no row, a day with two places stacks two buttons with the drop-off dot on the first and the pick-up dot on the last, and there are no rows at all without care.
 * Used by: the test run.
 */
import { render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { CareRowLine } from '@/lib/careRow';
import { CareRow, type CareLineItem } from './CareRow';

const dot = (initial: string) => ({ initial, hue: 'blue' as const, asked: false });
const line = (child: string, name: string, date: string, items: CareRowLine['items']): CareLineItem => ({ key: `row-${date}-${child}`, child, name, block: `${date}/${child}`, words: items.map((i) => i.title).join(' · '), hue: 'yellow', drop: null, pick: null, items, full: `${name}: ${items.map((i) => i.title).join(', ')}.`, onOpen: vi.fn() });
const item = (key: string, title: string, part: string, drop = false, pick = false): CareRowLine['items'][number] => ({ key, block: key, title, part, hue: 'yellow', drop: drop ? dot('J') : null, pick: pick ? dot('M') : null });
const columns = '52px repeat(2, minmax(0, 1fr))';
const days = ['2026-11-09', '2026-11-10'];

describe('the Care rows', () => {
  const lines = new Map([
    ['2026-11-09', [line('n', 'Nina', '2026-11-09', [item('a', 'De Rozenhoek', 'Morning', true), item('b', 'After-school', 'Afternoon', false, true)]), line('p', 'Pip', '2026-11-09', [item('c', 'De Berkhof', 'Full day', true, true)])]],
    ['2026-11-10', [line('p', 'Pip', '2026-11-10', [item('d', 'At Oma’s', 'Full day')])]],
  ]);

  it('is a row per child with care, named in the gutter and as a group, and none for a child without care', () => {
    render(<CareRow days={days} kids={['n', 'p', 's']} lines={lines} columns={columns} />);
    expect(screen.getByRole('group', { name: 'Care of Nina' })).toBeInTheDocument();
    expect(screen.getByRole('group', { name: 'Care of Pip' })).toBeInTheDocument();
    expect(screen.queryByRole('group', { name: /Tim/ })).toBeNull();
    expect(screen.queryByRole('group', { name: 'Care' })).toBeNull();
    expect(within(screen.getByRole('group', { name: 'Care of Nina' })).getByText('Nina')).toBeInTheDocument();
  });

  it('leaves out a child whose toggle is off and draws nothing without care', () => {
    const { container, rerender } = render(<CareRow days={days} kids={['p']} lines={lines} columns={columns} />);
    expect(screen.queryByRole('group', { name: 'Care of Nina' })).toBeNull();
    rerender(<CareRow days={days} kids={['n']} lines={new Map()} columns={columns} />);
    expect(container).toBeEmptyDOMElement();
  });

  it('stacks two places with the drop-off dot on the first and the pick-up dot on the last', () => {
    render(<CareRow days={days} kids={['n']} lines={lines} columns={columns} />);
    const [first, last] = screen.getAllByTestId('care-line');
    expect(first).toHaveTextContent('De Rozenhoek');
    expect(first).toHaveTextContent('AM');
    expect(first?.querySelector('[data-dot="drop"]')).toHaveTextContent('J');
    expect(first?.querySelector('[data-dot="pick"]')).toBeNull();
    expect(last).toHaveTextContent('After-school');
    expect(last?.querySelector('[data-dot="pick"]')).toHaveTextContent('M');
    expect(last?.querySelector('[data-dot="drop"]')).toBeNull();
  });
});
