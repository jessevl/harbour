/**
 * @file EntryPanelNote.test.tsx
 * @description The panel note while the typed New event line is open says what the line is doing, not that nothing is open.
 */
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { EntryPanelNote } from './EntryPanelNote';

describe('EntryPanelNote', () => {
  it('names the three keys of the typed line and never the empty panel text', () => {
    render(<EntryPanelNote />);
    const note = screen.getByTestId('entry-panel-note');
    expect(note).toHaveTextContent('Enter adds it');
    expect(note).toHaveTextContent('Tab');
    expect(note).toHaveTextContent('Esc');
    expect(note).not.toHaveTextContent('Open an event');
  });
});
