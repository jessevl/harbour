/**
 * @file ShortcutsSheet.test.tsx
 * @description The `?` sheet groups the keymap, keeps every row, bounds its height to the window and closes on Escape and on the backdrop.
 */
import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { SHORTCUT_ROWS } from '@/lib/shortcuts';
import { columnsOf, groupRows } from './shortcutGroups';
import { ShortcutsSheet } from './ShortcutsSheet';

describe('ShortcutsSheet', () => {
  it('groups every row of the keymap once', () => {
    const groups = groupRows(SHORTCUT_ROWS);
    expect(groups.map((g) => g.group)).toEqual(['Everywhere', 'Go to', 'Mail', 'Calendar']);
    expect(groups.flatMap((g) => g.rows)).toHaveLength(SHORTCUT_ROWS.length);
    expect(groups.find((g) => g.group === 'Go to')?.rows[0]?.label).toBe('Mail');
    expect(groups.find((g) => g.group === 'Mail')?.rows.some((r) => r.label === 'Reply to the sender')).toBe(true);
  });

  it('is never taller than the window and scrolls inside', () => {
    render(<ShortcutsSheet rows={SHORTCUT_ROWS} onClose={() => undefined} />);
    const dialog = screen.getByRole('dialog', { name: 'Keyboard shortcuts' });
    expect(dialog.className).toContain('max-h-[calc(100dvh-2rem)]');
    expect(screen.getByTestId('shortcut-list').className).toContain('overflow-y-auto');
    expect(within(dialog).getByText('New event')).toBeInTheDocument();
  });

  it('closes on Escape and on the backdrop', () => {
    const onClose = vi.fn();
    render(<ShortcutsSheet rows={SHORTCUT_ROWS} onClose={onClose} />);
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('dialog').parentElement as HTMLElement);
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it('sets whole groups in the columns, none starting with a row that has no heading', () => {
    const groups = groupRows(SHORTCUT_ROWS);
    for (const count of [1, 2, 3, 4]) {
      const columns = columnsOf(groups, count);
      expect(columns.length).toBeLessThanOrEqual(count);
      // Every row once, in order, under a heading; a part of a split group is headed "<group>, continued".
      expect(columns.flat().flatMap((s) => s.rows)).toHaveLength(SHORTCUT_ROWS.length);
      for (const column of columns) expect(column[0]?.title).toBeTruthy();
      const titles = columns.flat().map((s) => s.title);
      for (const title of titles.filter((t) => t.endsWith(', continued'))) expect(titles).toContain(title.replace(', continued', ''));
    }
    // Three columns: Go to is short since Care and Meals left the navigation, so the long Mail group goes on under its own heading to level them.
    const three = columnsOf(groups, 3);
    expect(three.flat().map((s) => s.title)).toEqual(['Everywhere', 'Go to', 'Mail', 'Mail, continued', 'Calendar']);
    expect(three.map((c) => c.map((s) => s.group))).toEqual([['Everywhere', 'Go to'], ['Mail'], ['Mail', 'Calendar']]);
  });

  it('splits a group only to level a lopsided layout, repeating its heading', () => {
    const rows = (n: number) => Array.from({ length: n }, (_, i) => ({ keys: ['x'], label: `Row ${i}` }));
    const columns = columnsOf([{ group: 'Small', rows: rows(3) }, { group: 'Big', rows: rows(30) }], 2);
    expect(columns.map((c) => c.map((s) => s.title))).toEqual([['Small', 'Big'], ['Big, continued']]);
    expect(columns.flat().flatMap((s) => s.rows)).toHaveLength(33);
  });

  it('renders the columns in the dialog', () => {
    render(<ShortcutsSheet rows={SHORTCUT_ROWS} onClose={() => undefined} />);
    expect(screen.getAllByTestId('shortcut-column').length).toBeGreaterThanOrEqual(1);
    for (const column of screen.getAllByTestId('shortcut-column')) expect(column.firstElementChild?.tagName).toBe('SECTION');
  });
});
