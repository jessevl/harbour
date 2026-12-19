/**
 * @file ShareLinkDialog.test.tsx
 * @description The Share as a link dialog: no link at first, busy times only is the default, making the link shows the address with Copy, a work calendar offers busy times only, and Revoke ends it.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { H3_DEFAULT_PEOPLE, h3Collections } from '@/api/fixtures/h3Week';
import type { CalCollection } from '@/api/davTypes';
import { ShareLinkDialog } from './ShareLinkDialog';

const api = vi.hoisted(() => ({
  getCalendarFeed: vi.fn(),
  publishCalendarFeed: vi.fn(),
  revokeCalendarFeed: vi.fn(),
}));
vi.mock('@/api/calendarApi', () => api);

const collections = h3Collections(H3_DEFAULT_PEOPLE);
const own = collections[0] as CalCollection;
const work = collections.find((c) => c.work) as CalCollection;

beforeEach(() => {
  api.getCalendarFeed.mockReset().mockResolvedValue({ active: false });
  api.publishCalendarFeed.mockReset().mockImplementation(async (_id: string, level: string) => ({ active: true, level, url: 'https://h.example/api/feed/tok/calendar.ics', fetches: 0 }));
  api.revokeCalendarFeed.mockReset().mockResolvedValue(undefined);
});

describe('ShareLinkDialog', () => {
  it('makes a busy-only link by default, shows it, and revokes it', async () => {
    render(<ShareLinkDialog collection={own} onClose={vi.fn()} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Make the link' }));
    expect(api.publishCalendarFeed).toHaveBeenCalledWith(own.id, 'busy');
    expect(((await screen.findByLabelText(/The link/)) as HTMLInputElement).value).toBe('https://h.example/api/feed/tok/calendar.ics');
    expect(screen.getByRole('button', { name: 'Copy' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Revoke the link' }));
    await waitFor(() => expect(api.revokeCalendarFeed).toHaveBeenCalledWith(own.id));
    await waitFor(() => expect(screen.queryByLabelText(/The link/)).toBeNull());
  });

  it('offers full details for an ordinary calendar and only busy times for a work calendar', async () => {
    const { unmount } = render(<ShareLinkDialog collection={own} onClose={vi.fn()} />);
    expect(await screen.findByRole('radio', { name: 'Full details' })).toBeInTheDocument();
    unmount();
    render(<ShareLinkDialog collection={work} onClose={vi.fn()} />);
    await screen.findByRole('button', { name: 'Make the link' });
    expect(screen.queryByRole('radio', { name: 'Full details' })).toBeNull();
  });
});
