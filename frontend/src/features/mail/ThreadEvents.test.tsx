/**
 * @file ThreadEvents.test.tsx
 * @description From a mail to its event: the thread's header has one line per event made from its mails ("In the calendar: Swimming lesson, Tue 10 Nov 15:00", the day alone for an all-day event), each a link to `/calendar?date&event`; none without events. "Found in this thread", once a finding is added, has Open beside Undo, to the event that accept made, and no Open when the person does not see that event.
 */
import type { AnchorHTMLAttributes } from 'react';
import { render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Finding, MailEvent, ThreadDetail } from '@/api/mailTypes';
import { useMailStore } from '@/stores/mailStore';
import { FoundCard } from './FoundCard';
import { ThreadHeader } from './ThreadHeader';

vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => <span /> }));
vi.mock('@frameer/shell/AppLink', () => ({ AppLink: (props: AnchorHTMLAttributes<HTMLAnchorElement> & { href: string }) => <a {...props} /> }));
// One household for every render, so the selectors see the same list each time.
const household = vi.hoisted(() => ({ household: { people: [] } }));
vi.mock('@/stores/householdStore', () => ({ useHouseholdStore: <T,>(select: (s: typeof household) => T) => select(household), selectPeople: (s: typeof household) => s.household.people }));

const swim: MailEvent = { collection: 'fam', object: 'ev1', title: 'Swimming lesson', start: '2026-11-10T15:00:00+01:00', end: '2026-11-10T16:00:00+01:00', allDay: false };
const sports: MailEvent = { collection: 'fam', object: 'ev2', title: 'Sports day', start: '2026-11-13T00:00:00+01:00', end: '2026-11-14T00:00:00+01:00', allDay: true };

function detail(events: MailEvent[]): ThreadDetail {
  return {
    thread: { id: 't', account: 'a', subject: 'Swimming', who: 'De Berkhof', participants: [], count: 1, unread: false, lastDate: '2026-11-04T20:14:00+01:00', snippet: '', chip: '', chipManual: false, inbox: true, folders: ['inbox'], hasAttachments: false, findings: { offered: 0, accepted: 1, kinds: ['event'], line: '' }, muted: false, draft: false, flagged: false, home: false, snoozedUntil: '', woke: false },
    messages: [],
    findings: [],
    events,
  };
}

const added: Finding = { id: 'f1', thread: 't', message: 'm', kind: 'event', state: 'accepted', confidence: 1, evidence: '', event: null, invite: null, ics: null, match: null, result: { kind: 'event', objects: [{ collection: 'fam', id: 'ev1' }] }, drift: null, supersededBy: null };

beforeEach(() => {
  useMailStore.setState({ detail: null, busy: [] });
});

describe('the thread’s event lines', () => {
  it('has a line per event, each a link to the calendar at its day with the event', () => {
    render(<ThreadHeader detail={detail([swim, sports])} />);
    const links = within(screen.getByTestId('thread-events')).getAllByRole('link');
    expect(links.map((l) => l.textContent)).toEqual(['In the calendar: Swimming lesson, Tue 10 Nov 15:00', 'In the calendar: Sports day, Fri 13 Nov']);
    expect(links.map((l) => l.getAttribute('href'))).toEqual(['/calendar?date=2026-11-10&event=ev1', '/calendar?date=2026-11-13&event=ev2']);
  });

  it('shows nothing without events', () => {
    render(<ThreadHeader detail={detail([])} />);
    expect(screen.queryByTestId('thread-events')).toBeNull();
  });
});

describe('Found in this thread', () => {
  it('has Open beside Undo for an added finding, to the event it made', () => {
    useMailStore.setState({ detail: detail([swim]) });
    render(<FoundCard findings={[added]} scope="thread" />);
    const open = screen.getByRole('link', { name: /^Open in the calendar/ });
    expect(open).toHaveTextContent('Open');
    expect(open.getAttribute('href')).toBe('/calendar?date=2026-11-10&event=ev1');
    expect(screen.getByRole('button', { name: 'Undo' })).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Added to the calendar');
  });

  it('has no Open when the person does not see the event', () => {
    useMailStore.setState({ detail: detail([]) });
    render(<FoundCard findings={[added]} scope="thread" />);
    expect(screen.queryByRole('link')).toBeNull();
    expect(screen.getByRole('button', { name: 'Undo' })).toBeInTheDocument();
  });
});
