/**
 * @file quickActions.test.ts
 * @description The quick actions' rules: the defaults, a pick into a tray slot or a swipe (the tray fills from the left, an action in another slot moves, None empties), and what an action is on one row in one place (Archive is Back to Inbox outside it, Read flips, no Delete in Trash, no Spam in Sent, Remind only in Sent, Snooze needs the Inbox or a snooze).
 */
import { describe, expect, it } from 'vitest';
import type { QuickActionChoice } from '@/api/types';
import { actionIn, DEFAULT_QUICK_ACTIONS, placeAction, rowAction, swipeWord } from './quickActions';

const choice = (hover: QuickActionChoice['hover']): QuickActionChoice => ({ hover, swipeRight: 'read', swipeLeft: 'archive' });
const inbox = { inbox: true, folders: ['inbox'], unread: true, flagged: false, snoozedUntil: '' };
const archived = { ...inbox, inbox: false, folders: ['f-archive'], unread: false };

describe('the defaults', () => {
  it('are Archive, Read, Snooze and Delete on hover; Read to the right and Archive to the left', () => {
    expect(DEFAULT_QUICK_ACTIONS).toEqual({ hover: ['archive', 'read', 'snooze', 'delete'], swipeRight: 'read', swipeLeft: 'archive' });
    expect(Object.isFrozen(DEFAULT_QUICK_ACTIONS)).toBe(true);
  });
});

describe('placeAction', () => {
  it('puts an action in a tray slot, replacing what was there', () => {
    expect(placeAction(choice(['archive', 'read']), { kind: 'hover', index: 1 }, 'star').hover).toEqual(['archive', 'star']);
  });
  it('fills the tray from the left: a pick past its end lands in the first free slot', () => {
    expect(placeAction(choice(['archive']), { kind: 'hover', index: 3 }, 'star').hover).toEqual(['archive', 'star']);
  });
  it('moves an action already in another slot, the slot’s action taking its place', () => {
    expect(placeAction(choice(['archive', 'read', 'snooze']), { kind: 'hover', index: 0 }, 'snooze').hover).toEqual(['snooze', 'read', 'archive']);
    expect(placeAction(choice(['archive', 'read']), { kind: 'hover', index: 3 }, 'archive').hover).toEqual(['read', 'archive']);
  });
  it('empties a slot with None, and the rest close up', () => {
    expect(placeAction(choice(['archive', 'read', 'snooze']), { kind: 'hover', index: 1 }, null).hover).toEqual(['archive', 'snooze']);
  });
  it('never holds more than four', () => {
    expect(placeAction(choice(['archive', 'read', 'snooze', 'delete']), { kind: 'hover', index: 9 }, 'star').hover).toEqual(['archive', 'read', 'snooze', 'star']);
  });
  it('sets a swipe, or none, without touching the tray', () => {
    const before = choice(['archive']);
    expect(placeAction(before, { kind: 'swipe', side: 'right' }, 'delete')).toEqual({ ...before, swipeRight: 'delete' });
    expect(placeAction(before, { kind: 'swipe', side: 'left' }, null)).toEqual({ ...before, swipeLeft: null });
    expect(before.swipeRight).toBe('read');
  });
});

describe('actionIn', () => {
  it('reads a slot', () => {
    const c = choice(['star']);
    expect(actionIn(c, { kind: 'hover', index: 0 })).toBe('star');
    expect(actionIn(c, { kind: 'hover', index: 2 })).toBeNull();
    expect(actionIn(c, { kind: 'swipe', side: 'left' })).toBe('archive');
  });
});

describe('rowAction', () => {
  it('archives from the Inbox and goes back to it from elsewhere', () => {
    expect(rowAction('archive', inbox, 'inbox')?.label).toBe('Archive');
    expect(rowAction('archive', archived, 'archive')?.label).toBe('Back to Inbox');
    expect(rowAction('archive', { ...archived, folders: [] }, 'sent')).toBeNull();
  });
  it('flips read and the star with the row', () => {
    expect(rowAction('read', inbox, 'inbox')?.label).toBe('Mark as read');
    expect(rowAction('read', archived, 'archive')?.label).toBe('Mark as unread');
    expect(rowAction('star', { ...inbox, flagged: true }, 'inbox')).toMatchObject({ label: 'Star', pressed: true });
    expect(rowAction('star', inbox, 'inbox')).toMatchObject({ label: 'Star', pressed: false });
  });
  it('leaves out what a place has no use for', () => {
    expect(rowAction('delete', inbox, 'trash')).toBeNull();
    expect(rowAction('spam', inbox, 'sent')).toBeNull();
    expect(rowAction('remind', inbox, 'inbox')).toBeNull();
    expect(rowAction('remind', inbox, 'sent')?.kind).toBe('pick');
    expect(rowAction('snooze', archived, 'archive')).toBeNull();
    expect(rowAction('snooze', { ...archived, snoozedUntil: '2026-11-10T07:30:00Z' }, 'snoozed')?.menu).toBe('snooze');
  });
  it('marks Delete as the dangerous one, and a choice opens its part of the menu', () => {
    expect(rowAction('delete', inbox, 'inbox')?.danger).toBe(true);
    expect(rowAction('move', inbox, 'inbox')).toMatchObject({ kind: 'pick', menu: 'move' });
  });
});

describe('swipeWord', () => {
  it('is one short word for what the swipe does now', () => {
    const word = (id: Parameters<typeof rowAction>[0], row = inbox, place: 'inbox' | 'archive' = 'inbox') => {
      const action = rowAction(id, row, place);
      return action ? swipeWord(action) : null;
    };
    expect(word('read')).toBe('Read');
    expect(word('read', archived, 'archive')).toBe('Unread');
    expect(word('archive')).toBe('Archive');
    expect(word('archive', archived, 'archive')).toBe('Inbox');
    expect(word('star')).toBe('Star');
    expect(word('star', { ...inbox, flagged: true })).toBe('Unstar');
    expect(word('delete')).toBe('Delete');
  });
});
