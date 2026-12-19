/**
 * @file guestChangeStore.test.ts
 * @description The question about a change to an event with guests: what counts as a change worth telling, who is told, and that changes made while a card is open come as one question when it closes.
 */
import { beforeEach, describe, expect, it } from 'vitest';
import { guestNames, guestsToTell, touchesGuests, useGuestChangeStore, type Asking } from './guestChangeStore';

const ask = (id: string, names = 'Koos'): Asking => ({ id, title: 'Dinner', emails: ['koos@example.org'], names });
const reset = () => useGuestChangeStore.setState({ waiting: {}, held: {}, asking: null });

describe('touchesGuests', () => {
  it('counts what guests plan around', () => {
    for (const field of ['summary', 'location', 'start', 'end', 'rrule', 'conference']) expect(touchesGuests({ [field]: 1 })).toBe(true);
  });
  it('leaves the private fields alone', () => {
    expect(touchesGuests({ description: 'x', reminders: [], car: true, for: [], transp: 'opaque', travel: 10 })).toBe(false);
  });
});

describe('guestsToTell and guestNames', () => {
  it('needs an organizer and leaves them out', () => {
    const guests = [{ email: 'jelle@harbour.test' }, { email: 'koos@example.org', name: 'Koos Bakker' }];
    expect(guestsToTell(guests, undefined)).toEqual([]);
    expect(guestsToTell(guests, { email: 'JELLE@harbour.test' })).toEqual([guests[1]]);
  });
  it('writes first names, then a count', () => {
    expect(guestNames([{ email: 'koos@x.org', name: 'Koos Bakker' }])).toBe('Koos');
    expect(guestNames([{ email: 'a@x.org', name: 'Anna' }, { email: 'tim@x.org' }])).toBe('Anna and tim');
    expect(guestNames([1, 2, 3, 4].map((n) => ({ email: `p${n}@x.org`, name: `P${n}` })))).toBe('P1, P2 and 2 others');
  });
});

describe('the question', () => {
  beforeEach(reset);
  it('comes at once for a change with nothing open', () => {
    useGuestChangeStore.getState().note(ask('a'));
    expect(useGuestChangeStore.getState().asking?.id).toBe('a');
  });
  it('waits for the card to close and then asks once for all its changes', () => {
    const s = useGuestChangeStore.getState();
    s.hold('a');
    s.note(ask('a'));
    s.note(ask('a'));
    s.note(ask('a'));
    expect(useGuestChangeStore.getState().asking).toBeNull();
    useGuestChangeStore.getState().release('a');
    expect(useGuestChangeStore.getState().asking?.id).toBe('a');
    expect(useGuestChangeStore.getState().answer()?.id).toBe('a');
    expect(useGuestChangeStore.getState().asking).toBeNull();
  });
  it('asks nothing when a card closes without changes', () => {
    const s = useGuestChangeStore.getState();
    s.hold('a');
    s.release('a');
    expect(useGuestChangeStore.getState().asking).toBeNull();
  });
  it('asks about another event after the first is answered, and a drag while asking follows the latest words', () => {
    const s = useGuestChangeStore.getState();
    s.note(ask('a'));
    s.note(ask('b', 'Anna'));
    expect(useGuestChangeStore.getState().asking?.id).toBe('a');
    s.note(ask('a', 'Koos and Tim'));
    expect(useGuestChangeStore.getState().asking?.names).toBe('Koos and Tim');
    useGuestChangeStore.getState().answer();
    expect(useGuestChangeStore.getState().asking?.id).toBe('b');
  });
});
