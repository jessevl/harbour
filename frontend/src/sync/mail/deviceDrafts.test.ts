/**
 * @file deviceDrafts.test.ts
 * @description The open draft's copy on the device against real (fake) IndexedDB: it round-trips, the stored bytes hold no readable text, a newer keep replaces the older, a drop removes it, the list is newest first, and the device owner's rules empty it (another person claims the device, sign-out) along with the rest of the device's mail.
 */
import { beforeEach, describe, expect, it } from 'vitest';
import type { DraftFields } from '@/lib/draftMerge';
import { claimDevice, releaseDevice } from '../deviceOwner';
import { offlineDb } from '../offlineDb';
import { dropLocalDraft, keepLocalDraft, loadLocalDraft, localDraftIds, type LocalDraft } from './deviceDrafts';

const fields = (text: string): DraftFields => ({ account: 'home', to: [], cc: [], bcc: [], subject: 'Saturday', body: { text, html: `<p>${text}</p>` } });
const local = (text: string, version = 1): LocalDraft => ({ fields: fields(text), version, base: { server: fields('Hi'), local: fields('Hi') } });

beforeEach(async () => {
  await releaseDevice();
});

describe('the draft kept on the device', () => {
  it('round-trips sealed: the stored bytes hold no readable text', async () => {
    await keepLocalDraft('d1', local('The school trip costs forty euros'));
    expect(await loadLocalDraft('d1')).toEqual(local('The school trip costs forty euros'));
    const stored = await offlineDb.mailDrafts.get('d1');
    expect(new TextDecoder().decode(new Uint8Array(stored?.data ?? new ArrayBuffer(0)))).not.toContain('school trip');
  });

  it('replaces an older keep, lists newest first and drops', async () => {
    await keepLocalDraft('d1', local('one'));
    await new Promise((resolve) => setTimeout(resolve, 5));
    await keepLocalDraft('d2', local('two'));
    // Keeps in the same millisecond would tie on their time; newest first needs them apart.
    await new Promise((resolve) => setTimeout(resolve, 5));
    await keepLocalDraft('d1', local('three', 2));
    expect((await loadLocalDraft('d1'))?.fields.body.text).toBe('three');
    expect(await localDraftIds()).toEqual(['d1', 'd2']);
    await dropLocalDraft('d1');
    expect(await loadLocalDraft('d1')).toBeUndefined();
  });

  it('is emptied at sign-out and when another person claims the device', async () => {
    await claimDevice('jelle');
    await keepLocalDraft('d1', local('mine'));
    await claimDevice('jelle');
    expect(await loadLocalDraft('d1')).toBeDefined();
    await claimDevice('mila');
    expect(await localDraftIds()).toEqual([]);

    await keepLocalDraft('d2', local('hers'));
    await releaseDevice();
    expect(await localDraftIds()).toEqual([]);
    await keepLocalDraft('d3', local('kept across an expired session?'));
    await releaseDevice(true);
    expect(await localDraftIds()).toEqual([]);
  });
});
