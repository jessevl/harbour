/**
 * @file emptyDraft.test.ts
 * @description An empty new mail is one with no recipient, no subject and no text beyond what it opened with (the signature); a reply, or any content, keeps the draft.
 */
import { describe, expect, it } from 'vitest';
import type { Draft } from '@/api/composeTypes';
import { isEmptyNewDraft } from './emptyDraft';

const draft = (patch: Partial<Draft> = {}): Draft => ({ kind: 'new', to: [], cc: [], bcc: [], subject: '', body: { text: '', html: '' }, ...patch }) as Draft;
const SIGNATURE = '-- Warm regards';
const person = { name: 'Wil', address: 'wil@example.org', card: '', home: '', members: [] };

describe('isEmptyNewDraft', () => {
  it('is empty with nothing added', () => {
    expect(isEmptyNewDraft(draft(), '')).toBe(true);
  });
  it('ignores the signature the draft opened with', () => {
    expect(isEmptyNewDraft(draft({ body: { text: SIGNATURE, html: '' } }), SIGNATURE)).toBe(true);
  });
  it('keeps a draft with a recipient, a subject or text', () => {
    expect(isEmptyNewDraft(draft({ to: [person] }), '')).toBe(false);
    expect(isEmptyNewDraft(draft({ bcc: [person] }), '')).toBe(false);
    expect(isEmptyNewDraft(draft({ subject: 'Hi' }), '')).toBe(false);
    expect(isEmptyNewDraft(draft({ body: { text: 'Hi', html: '' } }), '')).toBe(false);
  });
  it('never discards a reply', () => {
    expect(isEmptyNewDraft(draft({ kind: 'reply' }), '')).toBe(false);
  });
});
