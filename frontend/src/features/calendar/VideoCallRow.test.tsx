/**
 * @file VideoCallRow.test.tsx
 * @description Adding a video call (Jitsi or a pasted link), Join, Remove link, and the patch that writes the conference.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { videoLink } from '@/lib/videoLink';
import { fieldsOf, patchOf } from './eventEdit';
import { VideoCallRow } from './VideoCallRow';

registerHarbourIcons();

describe('VideoCallRow', () => {
  it('adds a Jitsi room with one click', () => {
    const onChange = vi.fn();
    render(<VideoCallRow link={null} added="" writable onChange={onChange} />);
    fireEvent.click(screen.getByRole('button', { name: 'Add video call' }));
    fireEvent.click(screen.getByRole('button', { name: /Jitsi/ }));
    expect(onChange).toHaveBeenCalledWith(expect.stringMatching(/^https:\/\/meet\.jit\.si\/harbour-[0-9a-f]{32}$/));
  });
  it('takes a pasted Zoom link and refuses an unknown one', () => {
    const onChange = vi.fn();
    render(<VideoCallRow link={null} added="" writable onChange={onChange} />);
    fireEvent.click(screen.getByRole('button', { name: 'Add video call' }));
    fireEvent.click(screen.getByRole('button', { name: 'Paste a link' }));
    fireEvent.change(screen.getByLabelText('Video call link'), { target: { value: 'https://example.com/x' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(onChange).not.toHaveBeenCalled();
    expect(screen.getByRole('alert')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Video call link'), { target: { value: 'https://us02web.zoom.us/j/99' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(onChange).toHaveBeenCalledWith('https://us02web.zoom.us/j/99');
  });
  it('shows Join and removes an added link', () => {
    const onChange = vi.fn();
    const link = videoLink({ conference: 'https://meet.jit.si/harbour-abc' });
    render(<VideoCallRow link={link} added="https://meet.jit.si/harbour-abc" writable onChange={onChange} />);
    expect(screen.getByTestId('video-join')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Remove link' }));
    expect(onChange).toHaveBeenCalledWith('');
  });
  it('offers no Remove for a link that lives in the place or notes', () => {
    render(<VideoCallRow link={videoLink({ location: 'https://zoom.us/j/1' })} added="" writable onChange={vi.fn()} />);
    expect(screen.queryByRole('button', { name: 'Remove link' })).toBeNull();
  });
});

describe('patchOf conference and show as', () => {
  const base = fieldsOf({ summary: 'x', start: '2026-11-10T10:00:00+01:00', end: '2026-11-10T11:00:00+01:00', allDay: false, for: [], car: false });
  const ctx = { tz: 'Europe/Amsterdam', tzid: 'Europe/Amsterdam', scope: 'series' as const };
  it('writes the conference and the transparency', () => {
    const { to } = patchOf({ ...base, conference: '', transp: 'opaque' }, { ...base, conference: 'https://meet.jit.si/harbour-a', transp: 'transparent' }, ctx);
    expect(to).toEqual({ conference: 'https://meet.jit.si/harbour-a', transp: 'transparent' });
  });
  it('removing writes an empty conference', () => {
    const { to, started } = patchOf({ ...base, conference: 'https://meet.jit.si/harbour-a' }, { ...base, conference: '' }, ctx);
    expect(to).toEqual({ conference: '' });
    expect(started).toEqual({ conference: 'https://meet.jit.si/harbour-a' });
  });
});
