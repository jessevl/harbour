/**
 * @file RepeatField.test.tsx
 * @description The repeat field of the event panels: it shows the rule it was given, writes a rule only when the person changes something (interval, weekdays, the nth weekday, the end), and leaves a rule it cannot show alone.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { RepeatField } from './RepeatField';

function field(value: string, over: { day?: string; allDay?: boolean } = {}) {
  const onChange = vi.fn();
  render(<RepeatField value={value} onChange={onChange} day={over.day ?? '2026-11-11'} allDay={over.allDay ?? false} tzid="Europe/Amsterdam" today="2026-11-06" />);
  return onChange;
}

describe('RepeatField', () => {
  it('shows no more than the frequency for an event that does not repeat', () => {
    field('');
    expect(screen.getByRole('combobox', { name: 'Repeat' })).toHaveTextContent('Does not repeat');
    expect(screen.queryByLabelText('Repeat every')).toBeNull();
  });

  it('writes nothing until the person changes something', () => {
    const onChange = field('FREQ=WEEKLY;BYDAY=WE;BYSETPOS=1;WKST=SU');
    expect(onChange).not.toHaveBeenCalled();
    expect(screen.getByTestId('repeat-field')).toHaveTextContent('Every Wednesday');
  });

  it('changes the interval and the weekdays', () => {
    const onChange = field('FREQ=WEEKLY;BYDAY=WE');
    fireEvent.change(screen.getByLabelText('Repeat every'), { target: { value: '2' } });
    expect(onChange).toHaveBeenLastCalledWith('FREQ=WEEKLY;INTERVAL=2;BYDAY=WE');
    fireEvent.click(screen.getByRole('button', { name: 'Friday' }));
    expect(onChange).toHaveBeenLastCalledWith('FREQ=WEEKLY;BYDAY=WE,FR');
    expect(screen.getByRole('button', { name: 'Wednesday' })).toHaveAttribute('aria-pressed', 'true');
  });

  it('keeps at least one weekday', () => {
    const onChange = field('FREQ=WEEKLY;BYDAY=WE');
    fireEvent.click(screen.getByRole('button', { name: 'Wednesday' }));
    expect(onChange).not.toHaveBeenCalled();
  });

  it('offers the nth weekday of the day for a monthly repeat', () => {
    field('FREQ=MONTHLY;BYDAY=2WE', { day: '2026-11-11' });
    expect(screen.getByRole('combobox', { name: 'Repeat monthly on' })).toHaveTextContent('On the second Wednesday');
  });

  it('ends by count', () => {
    const onChange = field('FREQ=DAILY;COUNT=5');
    fireEvent.change(screen.getByLabelText('Repeat times'), { target: { value: '8' } });
    expect(onChange).toHaveBeenLastCalledWith('FREQ=DAILY;COUNT=8');
  });

  it('shows a rule it cannot edit in words and leaves it alone', () => {
    const onChange = field('FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1');
    expect(screen.getByTestId('repeat-field')).toHaveAttribute('title', expect.stringContaining('another calendar app'));
    expect(screen.queryByLabelText('Repeat every')).toBeNull();
    expect(onChange).not.toHaveBeenCalled();
  });
});
