/**
 * @file mailRules.test.ts
 * @description What a rule says in words, the person's rules and the Home mailbox's as two ordered lists, and a rule moved up or down.
 */
import { describe, expect, it } from 'vitest';
import type { MailRule } from '@/api/mailTypes';
import { describeRule, moveRule, splitRules } from './mailRules';

function rule(id: string, over: Partial<MailRule> = {}): MailRule {
  return { id, owner: 'u', account: '', order: 1, name: id, builtin: '', match: { from: [], listId: '', subject: '', automated: false, family: false }, action: { chip: '', folder: '', to: '' }, enabled: true, ...over };
}

describe('describeRule', () => {
  it('says the built-in rules and a sender rule in words', () => {
    expect(describeRule(rule('a', { builtin: 'updates', match: { from: [], listId: '', subject: '', automated: true, family: false }, action: { chip: 'updates', folder: '', to: '' } }))).toBe('Automated and bulk mail → Updates');
    expect(describeRule(rule('b', { builtin: 'family', match: { from: [], listId: '', subject: '', automated: false, family: true }, action: { chip: '', folder: 'f1', to: '' } }), () => 'Family')).toBe('Family senders → into Family');
    expect(describeRule(rule('c', { match: { from: ['@club.example'], listId: '', subject: 'match', automated: false, family: false }, action: { chip: 'inbox', folder: '', to: '' } }))).toBe('From @club.example · Subject has “match” → Inbox');
    expect(describeRule(rule('e', { match: { from: ['zoe@x.example'], listId: '', subject: '', automated: false, family: false }, action: { chip: '', folder: '', to: 'spam' } }))).toBe('From zoe@x.example → Spam');
    expect(describeRule(rule('d', { match: { from: ['x@y.example'], listId: '', subject: '', automated: false, family: false }, action: { chip: '', folder: 'f1', to: '' } }), () => 'Receipts')).toBe('From x@y.example → into Receipts');
  });
});

describe('splitRules and moveRule', () => {
  it('keeps the person’s list and the Home mailbox’s apart, each by order', () => {
    const { mine, home } = splitRules([rule('b', { order: 2 }), rule('h', { owner: '', account: 'home' }), rule('a', { order: 0 })]);
    expect(mine.map((r) => r.id)).toEqual(['a', 'b']);
    expect(home.map((r) => r.id)).toEqual(['h']);
  });
  it('swaps a rule with its neighbour and stops at the ends', () => {
    const list = [rule('a'), rule('b'), rule('c')];
    expect(moveRule(list, 'b', -1)).toEqual(['b', 'a', 'c']);
    expect(moveRule(list, 'b', 1)).toEqual(['a', 'c', 'b']);
    expect(moveRule(list, 'a', -1)).toBeNull();
    expect(moveRule(list, 'c', 1)).toBeNull();
    expect(moveRule(list, 'zz', 1)).toBeNull();
  });
});
