/**
 * @file TitleField.test.tsx
 * @description The panel's title field: it is one line that wraps (a text area that grows), Enter submits the form around it instead of breaking the line, and a pasted line break becomes a space.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { TitleField } from './TitleField';

describe('TitleField', () => {
  it('writes what is typed, with line breaks as spaces', () => {
    const onChange = vi.fn();
    render(<TitleField value="" onChange={onChange} />);
    fireEvent.change(screen.getByRole('textbox', { name: 'Title' }), { target: { value: 'Planning\nwith Mila' } });
    expect(onChange).toHaveBeenCalledWith('Planning with Mila');
  });
  it('submits on Enter instead of adding a line', () => {
    const onSubmit = vi.fn((event: { preventDefault: () => void }) => event.preventDefault());
    render(
      <form onSubmit={onSubmit}>
        <TitleField value="A long title" onChange={() => undefined} />
      </form>,
    );
    const field = screen.getByRole('textbox', { name: 'Title' });
    expect(fireEvent.keyDown(field, { key: 'Enter' })).toBe(false);
    expect(onSubmit).toHaveBeenCalledTimes(1);
  });
  it('calls onEnter when it has one', () => {
    const onEnter = vi.fn();
    render(<TitleField value="x" onChange={() => undefined} onEnter={onEnter} />);
    fireEvent.keyDown(screen.getByRole('textbox', { name: 'Title' }), { key: 'Enter' });
    expect(onEnter).toHaveBeenCalledTimes(1);
  });
});
