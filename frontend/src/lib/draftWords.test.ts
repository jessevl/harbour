/**
 * @file draftWords.test.ts
 * @description A thread's reply draft is found once (a forward or an untouched draft is not one) and a draft's preview shows what the person wrote, never the quoted original, the forwarded block, the signature or "[picture: image]".
 */
import { describe, expect, it } from 'vitest';
import type { Draft } from '@/api/composeTypes';
import { draftPreview, replyDraftOf } from './draftWords';

const draft = (id: string, change: Partial<Draft>): Draft => ({ id, account: 'a', thread: 't1', kind: 'reply', to: [], cc: [], bcc: [], subject: '', body: { text: '', html: '' }, attachments: [], savedAt: '2026-11-09T08:00:00Z', providerSavedAt: '', version: 1, writer: '', savedBy: '', ...change });

describe('replyDraftOf', () => {
  it('finds the newest reply or reply-all draft of the thread', () => {
    const list = [draft('old', {}), draft('new', { kind: 'reply-all', savedAt: '2026-11-09T09:00:00Z' }), draft('fwd', { kind: 'forward' }), draft('other', { thread: 't2' }), draft('blank', { untouched: true, savedAt: '2026-11-09T10:00:00Z' })];
    expect(replyDraftOf(list, 't1')?.id).toBe('new');
    expect(replyDraftOf(list, 't3')).toBeNull();
    expect(replyDraftOf(list, '')).toBeNull();
  });
});

describe('draftPreview', () => {
  it('shows what was written, not the quote', () => {
    expect(draftPreview('Sounds good,\nsee you there.\n\nOn Mon 9 Nov 2026 09:40, Koos Bakker wrote:\n> Hi both,\n> Small thing')).toBe('Sounds good, see you there.');
  });
  it('is empty when only the quote is there', () => {
    expect(draftPreview('\n\nOn Mon 9 Nov 2026 09:40, Koos Bakker wrote:\n> Hi')).toBe('');
  });
  it('leaves out the signature, a forwarded block and picture placeholders', () => {
    expect(draftPreview('Thanks!\n[picture: image]\n-- \nJelle')).toBe('Thanks!');
    expect(draftPreview('FYI\n\n---------- Forwarded message ----------\nFrom: Wil')).toBe('FYI');
    expect(draftPreview('[picture: image]')).toBe('');
  });
  it('cuts a long line', () => {
    expect(draftPreview('x'.repeat(300))).toHaveLength(140);
  });
});
