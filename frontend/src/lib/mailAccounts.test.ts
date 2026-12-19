/**
 * @file mailAccounts.test.ts
 * @description The words for mail accounts: the pane's short line, the state in a sentence, what discovery found, what a failed sign-in test says and the light check of an address.
 */
import { describe, expect, it } from 'vitest';
import type { Discovered } from '@/api/mailTypes';
import { accountLine, accountTag, compactTag, rowAccountTag, failureWords, foundWords, looksLikeAddress, stateWords } from './mailAccounts';

describe('accountLine', () => {
  it('says the kind, "shared" for the Home mailbox, or what needs attention', () => {
    expect(accountLine({ home: false, protocol: 'imap', state: 'ok' })).toBe('IMAP');
    expect(accountLine({ home: false, protocol: 'jmap', state: 'syncing' })).toBe('JMAP');
    expect(accountLine({ home: true, protocol: 'imap', state: 'ok' })).toBe('shared');
    expect(accountLine({ home: false, protocol: 'imap', state: 'reconnect' })).toBe('sign in again');
    expect(accountLine({ home: true, protocol: 'imap', state: 'failing' })).toBe('not reaching');
  });
});

describe('stateWords', () => {
  it('counts the first index', () => {
    expect(stateWords({ state: 'indexing', progress: { done: 4200, total: 18311 }, error: '', lastSyncAt: '' })).toBe('Indexing 4,200 of 18,311');
    expect(stateWords({ state: 'ok', progress: null, error: '', lastSyncAt: '2026-11-09T08:00:00Z' })).toBe('Up to date');
    const partial = '“Receipts” could not be read (no such folder). The other folders are up to date; Harbour tries it again by itself.';
    expect(stateWords({ state: 'ok', progress: null, error: partial, lastSyncAt: '2026-11-09T08:00:00Z' })).toBe(partial);
    expect(stateWords({ state: 'failing', progress: null, error: 'timeout', lastSyncAt: '' })).toBe('Not reaching the server: timeout');
    expect(stateWords({ state: 'reconnect', progress: null, error: '', lastSyncAt: '' })).toContain('password was refused');
  });
});

describe('discovery and sign-in words', () => {
  const found: Discovered = { address: 'mila@harbour.test', protocol: 'imap', source: 'provider', imap: { host: 'imap.harbour.test', port: 993, security: 'tls' }, smtp: null, jmapUrl: '', username: 'mila@harbour.test', provider: '', note: '' };
  it('names the server and the protocol it found', () => {
    expect(foundWords(found)).toBe('imap.harbour.test (IMAP)');
    expect(foundWords({ ...found, protocol: 'jmap', jmapUrl: 'https://api.fastmail.com/jmap/session', provider: 'Fastmail' })).toBe('Fastmail: api.fastmail.com (JMAP)');
  });
  it('says which step failed and why, in plain words', () => {
    expect(failureWords({ step: 'imap', reason: 'auth', detail: '' })).toContain('refused the sign-in for reading mail (IMAP)');
    expect(failureWords({ step: 'smtp', reason: 'connect', detail: 'An admin can allow it.' })).toContain('An admin can allow it.');
    expect(failureWords({ step: 'jmap', reason: 'tls', detail: '' })).toContain('not encrypted');
  });
  it('checks an address lightly', () => {
    expect(looksLikeAddress(' mila@harbour.test ')).toBe(true);
    expect(looksLikeAddress('mila@')).toBe(false);
    expect(looksLikeAddress('mila harbour.test')).toBe(false);
  });
});

describe('accountTag', () => {
  const own = { id: 'j', home: false, name: 'Jelle', address: 'jelle@example.org' };
  const work = { id: 'w', home: false, name: 'Jelle', address: 'jelle@work.example' };
  const home = { id: 'h', home: true, name: 'Home', address: 'home@example.org' };
  it('is the name as the pane says it for a row, and the address for the reader', () => {
    expect(accountTag([own, home], 'j')).toEqual({ short: 'Jelle', full: 'jelle@example.org' });
    expect(accountTag([own, home], 'h')).toEqual({ short: 'Home mailbox', full: 'the Home mailbox' });
  });
  it('uses the address for a row when two accounts share a name', () => {
    expect(accountTag([own, work, home], 'w')?.short).toBe('jelle@work.example');
  });
  it('is nothing with one account and for an account the person does not hold', () => {
    expect(accountTag([own], 'j')).toBeNull();
    expect(accountTag([own, home], 'mila')).toBeNull();
  });
});

describe('rowAccountTag', () => {
  const own = { id: 'j', home: false, name: 'Jelle', address: 'jelle@example.org' };
  const work = { id: 'w', home: false, name: 'Work', address: 'jelle@work.example' };
  const home = { id: 'h', home: true, name: 'Home', address: 'home@example.org' };
  it('never tags the main account, even when the Home mailbox is listed first', () => {
    expect(rowAccountTag([own, home], 'j')).toBeNull();
    expect(rowAccountTag([home, own, work], 'j')).toBeNull();
  });
  it('tags the Home mailbox and the other accounts', () => {
    expect(rowAccountTag([own, home], 'h')?.short).toBe('Home mailbox');
    expect(rowAccountTag([own, work], 'w')?.short).toBe('Work');
  });
  it('is nothing with one account', () => {
    expect(rowAccountTag([own], 'j')).toBeNull();
    expect(rowAccountTag([home], 'h')).toBeNull();
  });
});

describe('compactTag', () => {
  it('is the first whole word, never half a word', () => {
    expect(compactTag('Home mailbox')).toBe('Home');
    expect(compactTag('Work')).toBe('Work');
    expect(compactTag('jelle@harbour.test')).toBe('jelle');
  });
  it('is empty when even the first word is long', () => {
    expect(compactTag('Verylongaccountname mail')).toBe('');
  });
});
