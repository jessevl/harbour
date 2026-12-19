/**
 * @file mailBlock.test.ts
 * @description Block sender's pure part: the newest sender who is not the person is the one blocked (none when only the person wrote), the question names them and says how to unblock, and a block rule is told from other rules.
 */
import { describe, expect, it } from 'vitest';
import type { MailRule, Participant } from '@/api/mailTypes';
import { blockQuestion, blockTarget, isBlockRule } from './mailBlock';

const p = (name: string, address: string, me = false): Participant => ({ name, address, me, card: '', hue: null });
const rule = (over: Partial<MailRule> = {}): MailRule => ({
  id: 'r1',
  owner: 'u1',
  account: '',
  order: 1,
  name: 'Block zoe@x.test',
  builtin: '',
  match: { from: ['zoe@x.test'], listId: '', subject: '', automated: false, family: false },
  action: { chip: '', folder: '', to: 'spam' },
  enabled: true,
  ...over,
});

describe('blockTarget', () => {
  it('takes the newest sender who is not the person', () => {
    expect(blockTarget({ participants: [p('Koos', 'koos@x.test'), p('Jelle', 'jelle@x.test', true), p('Zoe Zee', 'Zoe@X.test')] })).toEqual({ address: 'zoe@x.test', name: 'Zoe Zee' });
    expect(blockTarget({ participants: [p('', 'shop@x.test'), p('Jelle', 'jelle@x.test', true)] })).toEqual({ address: 'shop@x.test', name: 'shop@x.test' });
  });

  it('has no one to block when only the person wrote', () => {
    expect(blockTarget({ participants: [p('Jelle', 'jelle@x.test', true)] })).toBeNull();
    expect(blockTarget({ participants: [] })).toBeNull();
  });
});

describe('blockQuestion', () => {
  it('names the sender and says how to unblock', () => {
    const q = blockQuestion({ address: 'zoe@x.test', name: 'Zoe Zee' });
    expect(q.title).toBe('Block Zoe Zee?');
    expect(q.message).toContain('Zoe Zee (zoe@x.test) goes to Spam');
    expect(q.message).toContain('“Block zoe@x.test” in Rules');
    expect(blockQuestion({ address: 'shop@x.test', name: 'shop@x.test' }).message).toContain('New mail from shop@x.test goes');
  });
});

describe('isBlockRule', () => {
  it('tells a block from other rules', () => {
    expect(isBlockRule(rule())).toBe(true);
    expect(isBlockRule(rule({ action: { chip: 'updates', folder: '', to: '' } }))).toBe(false);
    expect(isBlockRule(rule({ match: { from: ['a@x', 'b@x'], listId: '', subject: '', automated: false, family: false } }))).toBe(false);
    expect(isBlockRule(rule({ match: { from: ['zoe@x.test'], listId: '', subject: 'sale', automated: false, family: false } }))).toBe(false);
  });
});
