/**
 * @file useRefusedField.test.tsx
 * @description A form's refused field: a field the form shows is marked (aria-invalid, its sentence under it and as its description), takes the focus and leaves the form no second line; typing in it takes the mark away; a field the form does not show is said in the form's line (its sentence from `words`, else "Check what you entered."); any other failure keeps the words of api/requestError; a field that saves on blur keeps no focus and its note is an alert.
 */
import { useState } from 'react';
import { ClientResponseError } from 'pocketbase';
import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Input } from '@frameer/components';
import { RefusedNote } from './RefusedNote';
import { useRefusedField } from './useRefusedField';

const answer = (status: number, data: Record<string, unknown> = {}) => new ClientResponseError({ url: '/api/x', status, response: { status, message: 'the server’s own text', data } });

const FIELDS = { name: 'Enter a name of up to 100 characters.', notes: 'Keep the notes under 1,000 letters.' };
const WORDS = { server: 'The server address does not work. Go back to change it.' };

function Form({ error, focus = true }: { error: unknown; focus?: boolean }) {
  const refused = useRefusedField(FIELDS, { words: WORDS, focus });
  const [line, setLine] = useState('');
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        setLine(refused.fail(error, 'Could not save it') ?? '');
      }}
    >
      <Input {...refused.mark('name')} error={refused.said('name')} label="Name" />
      <textarea {...refused.mark('notes')} aria-label="Notes" />
      <RefusedNote text={refused.said('notes')} live={!focus} />
      <button type="submit">Save</button>
      {line ? <p role="alert">{line}</p> : null}
    </form>
  );
}

let warn: ReturnType<typeof vi.spyOn>;
beforeEach(() => {
  warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined);
});
afterEach(() => warn.mockRestore());

describe('useRefusedField', () => {
  it('marks the refused field with its sentence and gives it the focus; the form says nothing else', () => {
    render(<Form error={answer(400, { fields: { name: 'too long' } })} />);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    const name = screen.getByLabelText('Name');
    expect(name).toHaveAttribute('aria-invalid', 'true');
    expect(name).toHaveAttribute('aria-description', FIELDS.name);
    expect(name).toHaveFocus();
    expect(screen.getByText(FIELDS.name)).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.queryByText(/too long|server’s own/)).not.toBeInTheDocument();
  });

  it('takes the mark away once the field is typed in', () => {
    render(<Form error={answer(400, { name: { code: 'validation_invalid_value', message: 'Invalid value.' } })} />);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    const name = screen.getByLabelText('Name');
    expect(name).toHaveAttribute('aria-invalid', 'true');
    fireEvent.input(name, { target: { value: 'Nina' } });
    expect(name).not.toHaveAttribute('aria-invalid');
    expect(screen.queryByText(FIELDS.name)).not.toBeInTheDocument();
  });

  it('says a refused field the form does not show in its line', () => {
    render(<Form error={answer(400, { fields: { server: 'no host' } })} />);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(screen.getByRole('alert')).toHaveTextContent(WORDS.server);
    expect(screen.getByLabelText('Name')).not.toHaveAttribute('aria-invalid');
  });

  it('asks to check what was entered for a field it has no words for', () => {
    render(<Form error={answer(400, { fields: { colour: 'no' } })} />);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(screen.getByRole('alert')).toHaveTextContent('Could not save it. Check what you entered.');
  });

  it('keeps the words of other failures', () => {
    render(<Form error={answer(500)} />);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(screen.getByRole('alert')).toHaveTextContent('Could not save it. Something went wrong on the server. Try again in a moment.');
  });

  it('leaves the focus where it is for a field that saves on blur, and its note is an alert', () => {
    render(<Form error={answer(400, { fields: { notes: 'too long' } })} focus={false} />);
    const save = screen.getByRole('button', { name: 'Save' });
    save.focus();
    fireEvent.click(save);
    expect(screen.getByLabelText('Notes')).toHaveAttribute('aria-invalid', 'true');
    expect(save).toHaveFocus();
    expect(screen.getByRole('alert')).toHaveTextContent(FIELDS.notes);
  });
});
