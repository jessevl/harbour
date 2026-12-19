/**
 * @file guests.test.ts
 * @description The guests of an event as chips and back: an invited guest keeps their answer, a new address has none, a home expands to its adults, and the answers read in words.
 */
import { describe, expect, it } from 'vitest';
import { answerLabel, guestRecipients, guestsAfter } from './guests';

const koos = { email: 'koos@example.org', name: 'Koos', partstat: 'accepted' };

describe('guests', () => {
  it('shows each guest as a chip', () => {
    expect(guestRecipients([koos])).toEqual([{ name: 'Koos', address: 'koos@example.org', card: '', home: '', members: [] }]);
  });

  it('keeps the answer of a guest who stays and gives a new one none', () => {
    const chips = [...guestRecipients([koos]), { name: 'anna@example.org', address: 'anna@example.org', card: '', home: '', members: [] }];
    expect(guestsAfter([koos], chips)).toEqual([koos, { email: 'anna@example.org' }]);
  });

  it('drops a guest whose chip was removed and expands a home', () => {
    const home = { name: 'The de Vries home', address: '', card: '', home: 'h1', members: [{ name: 'Wil', address: 'wil@example.org', role: 'adult' }, { name: 'Silke', address: 'silke@example.org', role: 'adult' }] };
    expect(guestsAfter([koos], [home])).toEqual([{ email: 'wil@example.org', name: 'Wil' }, { email: 'silke@example.org', name: 'Silke' }]);
  });

  it('says each answer', () => {
    expect(['accepted', 'tentative', 'declined', 'needs-action', undefined].map(answerLabel)).toEqual(['Accepted', 'Maybe', 'Declined', 'No answer yet', 'No answer yet']);
  });
});
