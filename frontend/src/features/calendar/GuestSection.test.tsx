/**
 * @file GuestSection.test.tsx
 * @description The guest section of the event panel: each guest's answer in words, adding an address queues a patch of the attendees that keeps the answers already given, removing a chip drops that guest, and a person who may not change the event only reads the answers.
 */
import { fireEvent, render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { queuePatch } from '@/sync/dav/operations';
import { GuestSection } from './GuestSection';

vi.mock('@/sync/dav/operations', () => ({ queuePatch: vi.fn(async () => undefined) }));
vi.mock('@/api/composeApi', () => ({ searchRecipients: vi.fn(async () => []) }));

registerHarbourIcons();
const koos = { email: 'koos@example.org', name: 'Koos', partstat: 'accepted' };
const anna = { email: 'anna@example.org' };

beforeEach(() => {
  vi.mocked(queuePatch).mockClear();
});

describe('GuestSection', () => {
  it('shows what each guest answered', () => {
    render(<GuestSection objectId="o1" guests={[koos, anna, { email: 'sam@example.org', partstat: 'declined' }, { email: 'jo@example.org', partstat: 'tentative' }]} writable={false} />);
    const list = within(screen.getByRole('list', { name: 'Guest answers' }));
    expect(list.getByText('Accepted')).toBeInTheDocument();
    expect(list.getAllByText('No answer yet')).toHaveLength(1);
    expect(list.getByText('Declined')).toBeInTheDocument();
    expect(list.getByText('Maybe')).toBeInTheDocument();
    expect(screen.queryByRole('combobox')).toBeNull();
  });

  it('adds a typed address and keeps the answers already given', () => {
    render(<GuestSection objectId="o1" guests={[koos]} writable />);
    const field = screen.getByRole('combobox');
    fireEvent.change(field, { target: { value: 'anna@example.org' } });
    fireEvent.keyDown(field, { key: 'Enter' });
    expect(queuePatch).toHaveBeenCalledWith('o1', expect.objectContaining({ scope: 'series', to: { attendees: [koos, { email: 'anna@example.org' }] } }));
  });

  it('removes a guest with the chip’s button', () => {
    render(<GuestSection objectId="o1" guests={[koos, anna]} writable />);
    fireEvent.click(screen.getByRole('button', { name: 'Remove Koos' }));
    expect(queuePatch).toHaveBeenCalledWith('o1', expect.objectContaining({ to: { attendees: [anna] } }));
  });

  it('shows nothing for an event without guests that cannot be changed', () => {
    const { container } = render(<GuestSection objectId="o1" guests={[]} writable={false} />);
    expect(container).toBeEmptyDOMElement();
  });
});
