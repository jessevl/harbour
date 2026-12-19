/**
 * @file SecondZonePicker.test.tsx
 * @description The second-zone picker: closed until the store opens it, picking a zone keeps it and closes, Remove clears it.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useCalendarPrefs } from '@/stores/calendarPrefsStore';
import { SecondZonePicker } from './SecondZonePicker';

describe('SecondZonePicker', () => {
  beforeEach(() => useCalendarPrefs.setState({ secondZone: '', zonePicker: null }));

  it('is closed until opened, and picking a zone keeps it and closes', () => {
    render(<SecondZonePicker />);
    expect(screen.queryByTestId('zone-picker')).toBeNull();
    useCalendarPrefs.getState().setZonePicker('view');
    return screen.findByTestId('zone-picker').then(() => {
      fireEvent.change(screen.getByLabelText('Second time zone'), { target: { value: 'America/New_York' } });
      expect(useCalendarPrefs.getState().secondZone).toBe('America/New_York');
      expect(useCalendarPrefs.getState().zonePicker).toBeNull();
    });
  });

  it('focuses the city field when it opens, and its keys do not reach the window', async () => {
    const onWindow = vi.fn();
    window.addEventListener('keydown', onWindow);
    render(<SecondZonePicker />);
    act(() => useCalendarPrefs.getState().setZonePicker('view'));
    const field = await screen.findByLabelText('Second time zone');
    await waitFor(() => expect(field).toHaveFocus());
    fireEvent.keyDown(field, { key: 'y' });
    expect(onWindow).not.toHaveBeenCalled();
    window.removeEventListener('keydown', onWindow);
  });

  it('removes the zone', async () => {
    useCalendarPrefs.setState({ secondZone: 'Asia/Tokyo', zonePicker: 'gutter' });
    render(<SecondZonePicker />);
    fireEvent.click(await screen.findByRole('button', { name: 'Remove' }));
    expect(useCalendarPrefs.getState().secondZone).toBe('');
    expect(useCalendarPrefs.getState().zonePicker).toBeNull();
  });
});
