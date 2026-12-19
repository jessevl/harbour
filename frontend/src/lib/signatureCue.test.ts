/**
 * @file signatureCue.test.ts
 * @description The signature cue names the address's own signature, the account's when an alias has none (and says so), or none.
 */
import { describe, expect, it } from 'vitest';
import { aliasSignatureNote, signatureCue } from './signatureCue';

const account = (over: Partial<Parameters<typeof signatureCue>[0]> = {}) => ({ address: 'jelle@harbour.test', signature: 'Jelle', signatureHtml: '<p>Jelle</p>', aliases: [], ...over });
const alias = (address: string, signature = '') => ({ address, name: '', signature, signatureHtml: signature ? `<p>${signature}</p>` : '' });

describe('signatureCue', () => {
  it('names the account for its own address', () => {
    expect(signatureCue(account(), '')).toEqual({ source: 'account', text: 'Signature: the one of jelle@harbour.test' });
    expect(signatureCue(account(), 'JELLE@harbour.test').source).toBe('account');
  });
  it('names an alias with its own signature', () => {
    const a = account({ aliases: [alias('shop@example.org', 'Shop team')] });
    expect(signatureCue(a, 'shop@example.org')).toEqual({ source: 'own', text: 'Signature: the one of shop@example.org' });
  });
  it('says so when an alias falls back to the account signature', () => {
    const a = account({ aliases: [alias('shop@example.org')] });
    expect(signatureCue(a, 'shop@example.org')).toEqual({ source: 'account', text: 'Signature: the one of jelle@harbour.test, as shop@example.org has none of its own' });
  });
  it('says none when neither has one', () => {
    const a = account({ signature: '', signatureHtml: '', aliases: [alias('shop@example.org')] });
    expect(signatureCue(a, 'shop@example.org')).toEqual({ source: 'none', text: 'No signature' });
    expect(signatureCue(a, '').source).toBe('none');
  });
});

describe('aliasSignatureNote', () => {
  it('says what mail from the alias carries in each case', () => {
    const base = account({ aliases: [alias('shop@example.org')] });
    expect(aliasSignatureNote(base, alias('shop@example.org', 'Shop team'))).toBe("Mail from shop@example.org carries this signature instead of the account's.");
    expect(aliasSignatureNote(base, alias('shop@example.org'))).toBe('shop@example.org has none of its own: mail from it carries the signature of jelle@harbour.test.');
    expect(aliasSignatureNote(account({ signature: '', signatureHtml: '' }), alias('shop@example.org'))).toBe('Neither shop@example.org nor jelle@harbour.test has a signature, so mail from it has none.');
  });
});
