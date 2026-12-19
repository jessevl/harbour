/**
 * @file signatureCue.ts
 * @description Which signature a mail written from an address carries, in plain words: the address's own, the account's (an alias with no signature of its own falls back to it, so it says so) or none. The compose screen shows it under From when the account has more than one address, and the alias settings show the same sentence under an empty signature.
 * Used by: the compose screen (From row) and Settings › Mail accounts (an alias).
 */
import type { MailAccount } from '@/api/mailTypes';

export type SignatureSource = 'own' | 'account' | 'none';

const written = (s: { signature: string; signatureHtml: string }): boolean => s.signature.trim() !== '' || s.signatureHtml.trim() !== '';

/** The signature of mail written from `from` ('' or the account's own address for the main address) of `account`. */
export function signatureCue(account: Pick<MailAccount, 'address' | 'signature' | 'signatureHtml' | 'aliases'>, from: string): { source: SignatureSource; text: string } {
  const key = from.trim().toLowerCase();
  const alias = key && key !== account.address.toLowerCase() ? account.aliases.find((a) => a.address.toLowerCase() === key) : undefined;
  if (alias && written(alias)) return { source: 'own', text: `Signature: the one of ${alias.address}` };
  if (written(account)) {
    return alias ? { source: 'account', text: `Signature: the one of ${account.address}, as ${alias.address} has none of its own` } : { source: 'account', text: `Signature: the one of ${account.address}` };
  }
  return { source: 'none', text: 'No signature' };
}

/** The sentence under an alias's signature field in the settings: what mail from the alias carries, said whether the field is filled or empty. */
export function aliasSignatureNote(account: Pick<MailAccount, 'address' | 'signature' | 'signatureHtml' | 'aliases'>, alias: { address: string; signature: string; signatureHtml: string }): string {
  if (written(alias)) return `Mail from ${alias.address} carries this signature instead of the account's.`;
  if (written(account)) return `${alias.address} has none of its own: mail from it carries the signature of ${account.address}.`;
  return `Neither ${alias.address} nor ${account.address} has a signature, so mail from it has none.`;
}
