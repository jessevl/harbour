/**
 * @file FoundCard.test.tsx
 * @description An `invite` finding in Found in this mail: Accept, Maybe and Decline answer through the store with the matching `response`, a cancellation offers Remove from calendar, and an answered invitation offers Undo.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Finding } from '@/api/mailTypes';
import { useMailStore } from '@/stores/mailStore';
import { FoundCard } from './FoundCard';

vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => null }));
vi.mock('@/api/calendarApi', () => ({ getCollections: () => Promise.resolve([]) }));

const accept = vi.fn(() => Promise.resolve());
const undoFinding = vi.fn(() => Promise.resolve());

const invite = (method: 'REQUEST' | 'CANCEL', state: Finding['state'] = 'offered'): Finding =>
  ({
    id: 'i1', thread: 't1', message: 'm', kind: 'invite', state, confidence: 1, evidence: '', event: null, ics: null, match: null, drift: null, supersededBy: null,
    result: state === 'accepted' ? { kind: 'invite', with: [], objects: [] } : null,
    invite: { method, organizer: { name: 'Wil', address: 'wil@example.org' }, event: { summary: 'Barbecue', start: { dateTime: '2026-11-21T17:00:00', tzid: 'Europe/Amsterdam' }, end: null, allDay: false, location: '', rrule: '' } },
  }) as unknown as Finding;

beforeEach(() => {
  vi.clearAllMocks();
  useMailStore.setState({ accept, undoFinding } as never);
});

describe('FoundCard invitations', () => {
  it('answers Accept, Maybe and Decline with the matching response', () => {
    render(<FoundCard findings={[invite('REQUEST')]} scope="mail" />);
    fireEvent.click(screen.getByRole('button', { name: 'Accept' }));
    fireEvent.click(screen.getByRole('button', { name: 'Maybe' }));
    fireEvent.click(screen.getByRole('button', { name: 'Decline' }));
    expect(accept.mock.calls).toEqual([['i1'], ['i1', 'tentative'], ['i1', 'declined']]);
  });

  it('offers Remove from calendar for a cancellation', () => {
    render(<FoundCard findings={[invite('CANCEL')]} scope="mail" />);
    expect(screen.queryByRole('button', { name: 'Maybe' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Remove from calendar' }));
    expect(accept).toHaveBeenCalledWith('i1');
  });

  it('offers Undo once the invitation is answered', () => {
    render(<FoundCard findings={[invite('REQUEST', 'accepted')]} scope="mail" />);
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect(undoFinding).toHaveBeenCalledWith('i1');
  });
});
