/**
 * @file saveWords.test.ts
 * @description "Saved" is said only after something was typed: a fresh draft the server still counts as untouched says nothing; a draft that is saving, failed or kept at the provider says so.
 */
import { describe, expect, it } from 'vitest';
import type { Draft } from '@/api/composeTypes';
import { saveWords } from './saveWords';

const draft = (change: Partial<Draft>): Draft => ({ id: 'd', account: 'a', thread: '', kind: 'new', to: [], cc: [], bcc: [], subject: '', body: { text: '', html: '' }, attachments: [], savedAt: '', providerSavedAt: '', version: 1, writer: '', savedBy: '', ...change });

describe('saveWords', () => {
  it('says nothing for a draft nobody has typed in', () => {
    expect(saveWords('saved', draft({ untouched: true }))).toBe('');
  });
  it('says Saved once something was typed, and "as a draft" once the provider holds it', () => {
    expect(saveWords('saved', draft({ untouched: false }))).toBe('Saved');
    expect(saveWords('saved', draft({ providerSavedAt: '2026-11-09T08:00:00Z' }))).toBe('Saved as a draft');
  });
  it('says Saving and the failure even for an untouched draft', () => {
    expect(saveWords('dirty', draft({ untouched: true }))).toBe('Saving…');
    expect(saveWords('failed', draft({ untouched: true }))).toBe('Not saved yet · trying again');
  });
});
