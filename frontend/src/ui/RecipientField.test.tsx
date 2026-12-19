/**
 * @file RecipientField.test.tsx
 * @description The address row: a pasted list becomes chips at once (what is not an address stays in the field), "Name <address>" is taken with Enter, leaving the field makes the rest a marked chip in compose (`invalid="chip"`) and leaves it as text elsewhere, and a press on a marked chip puts it back in the field to correct.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { useState } from 'react';
import { describe, expect, it, vi } from 'vitest';
import type { Recipient } from '@/api/composeTypes';
import { RecipientField } from './RecipientField';

vi.mock('@frameer/components', () => ({ ChromeIcon: () => null, useContextMenu: () => ({ triggerProps: {}, menu: null }) }));
vi.mock('@/api/composeApi', () => ({ searchRecipients: vi.fn(() => Promise.resolve([])) }));
vi.mock('@/lib/dnd/useDnd', () => ({ dragSourceProps: () => ({}), useDropTarget: () => ({}) }));

function Field({ invalid }: { invalid?: 'chip' | 'keep' }) {
  const [value, setValue] = useState<Recipient[]>([]);
  return <RecipientField label="To" value={value} onChange={setValue} invalid={invalid ?? 'keep'} />;
}

const input = () => screen.getByRole('combobox');
const chips = () => screen.queryAllByTestId('recipient');

describe('RecipientField', () => {
  it('turns a pasted list into chips and leaves what is not an address in the field', () => {
    render(<Field />);
    fireEvent.paste(input(), { clipboardData: { getData: () => '"de Vries, Wil" <wil@x.nl>; silke@x.nl, Ben' } });
    expect(chips()).toHaveLength(2);
    expect(chips()[0]).toHaveTextContent('de Vries, Wil');
    expect(chips()[1]).toHaveTextContent('silke@x.nl');
    expect(input()).toHaveValue('Ben');
  });

  it('takes "Name <address>" with Enter', () => {
    render(<Field />);
    fireEvent.change(input(), { target: { value: 'Wil <wil@x.nl>' } });
    fireEvent.keyDown(input(), { key: 'Enter' });
    expect(chips()).toHaveLength(1);
    expect(chips()[0]).toHaveTextContent('Wil');
    expect(input()).toHaveValue('');
  });

  it('makes what is left a marked chip on leaving the field in compose, and gives it back to correct', () => {
    render(<Field invalid="chip" />);
    fireEvent.change(input(), { target: { value: 'wil@x' } });
    fireEvent.blur(input());
    expect(chips()).toHaveLength(1);
    expect(chips()[0]).toHaveAttribute('data-invalid', 'true');
    fireEvent.click(screen.getByRole('button', { name: 'wil@x is not an e-mail address. Correct it' }));
    expect(chips()).toHaveLength(0);
    expect(input()).toHaveValue('wil@x');
  });

  it('keeps such text in the field where invalid chips are not wanted (the event’s guests)', () => {
    render(<Field />);
    fireEvent.change(input(), { target: { value: 'Opa' } });
    fireEvent.blur(input());
    expect(chips()).toHaveLength(0);
    expect(input()).toHaveValue('Opa');
  });
});
