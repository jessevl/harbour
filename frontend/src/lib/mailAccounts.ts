/**
 * @file mailAccounts.ts
 * @description The words for mail accounts: an account's name in the pane ("Home mailbox" for the shared one), which mailbox a thread is in (when there is more than one), the short line in the pane ("IMAP", "JMAP", "shared", or what is wrong), the state of an account as Settings says it ("Indexing 4,200 of 18,311"), what the found settings say, what a failed sign-in test says (which step and why, in plain words), and a light check of an address before the server is asked.
 * Used by: the Mail pane, the thread rows and the reader's head, and Settings › Mail accounts.
 */
import type { Discovered, MailAccount, SignInFailure } from '@/api/mailTypes';

/** What the pane and the folders heading call an account: "Home mailbox", else its name or address. */
export function accountName(account: Pick<MailAccount, 'home' | 'name' | 'address'>): string {
  return account.home ? 'Home mailbox' : account.name || account.address;
}

/** Which mailbox a thread is in: `short` for its row, the account's name as the pane shows it (its address when two accounts share a name), and `full` for the reader after "In", "the Home mailbox" or the address. Null when the person has only one account (nothing to tell apart), and for an account they do not hold (a thread another adult shared). */
export function accountTag(accounts: Pick<MailAccount, 'id' | 'home' | 'name' | 'address'>[], id: string): { short: string; full: string } | null {
  if (accounts.length < 2) return null;
  const account = accounts.find((a) => a.id === id);
  if (!account) return null;
  const name = accountName(account);
  const shared = accounts.some((a) => a.id !== id && accountName(a) === name);
  return { short: shared ? account.address : name, full: account.home ? 'the Home mailbox' : account.address };
}

/** The tag on a list row: only where it tells mailboxes apart. Your main mailbox (the first account of yours that is not the Home mailbox) never carries one, since most of the list is from it; the Home mailbox and your other accounts do, so a thread that is not from your own address is easy to see. Null with one account. */
export function rowAccountTag(accounts: Pick<MailAccount, 'id' | 'home' | 'name' | 'address'>[], id: string): { short: string; full: string } | null {
  const main = accounts.find((a) => !a.home);
  if (main && main.id === id) return null;
  return accountTag(accounts, id);
}

/** The tag of a compact row, which has room for one short word: the first whole word of the tag ("Home" for "Home mailbox"), never half a word with an ellipsis; '' when even that is long (the full name is in the tooltip). */
export function compactTag(short: string): string {
  const word = short.trim().split(/[\s@.]+/)[0] ?? '';
  return word.length <= 10 ? word : '';
}

/** One word or two beside an account in the pane: its kind, or what needs attention. */
export function accountLine(account: Pick<MailAccount, 'home' | 'protocol' | 'state'>): string {
  if (account.state === 'reconnect') return 'sign in again';
  if (account.state === 'failing') return 'not reaching';
  if (account.state === 'disconnected') return 'disconnected';
  if (account.home) return 'shared';
  return account.protocol === 'jmap' ? 'JMAP' : 'IMAP';
}

/** The state of an account in a sentence. */
export function stateWords(account: Pick<MailAccount, 'state' | 'progress' | 'error' | 'lastSyncAt'>): string {
  switch (account.state) {
    case 'indexing':
      return account.progress ? `Indexing ${account.progress.done.toLocaleString('en-GB')} of ${account.progress.total.toLocaleString('en-GB')}` : 'Indexing the first mail';
    case 'syncing':
      return 'Checking for new mail';
    case 'ok':
      // An `ok` account with an error is up to date except for what the error names (a folder that could not be read).
      if (account.error) return account.error;
      return account.lastSyncAt ? 'Up to date' : 'Connected';
    case 'failing':
      return account.error ? `Not reaching the server: ${account.error}` : 'Not reaching the server';
    case 'reconnect':
      return 'The password was refused. Enter it again to reconnect.';
    case 'disconnected':
      return 'Its sign-in was disconnected, so Harbour stopped reading it.';
  }
}

/** The provider's name and protocol for a found address: "imap.example.org (IMAP)". */
export function foundWords(found: Discovered): string {
  const protocol = found.protocol === 'jmap' ? 'JMAP' : 'IMAP';
  const host = found.protocol === 'jmap' ? safeHost(found.jmapUrl) : (found.imap?.host ?? '');
  const who = found.provider ? `${found.provider}: ` : '';
  return `${who}${host ? `${host} ` : ''}(${protocol})`.trim();
}

function safeHost(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

const STEP: Record<SignInFailure['step'], string> = { imap: 'reading mail (IMAP)', smtp: 'sending mail (SMTP)', jmap: 'the JMAP server' };

/** What a failed sign-in test says. Nothing was saved. */
export function failureWords(failure: SignInFailure): string {
  const step = STEP[failure.step];
  switch (failure.reason) {
    case 'auth':
      return `The server refused the sign-in for ${step}. Check the password (an app password for providers that ask for one).`;
    case 'tls':
      return `The connection for ${step} is not encrypted or its certificate is not trusted, so Harbour did not sign in.`;
    case 'connect':
      return failure.detail ? `Harbour could not reach the server for ${step}. ${failure.detail}` : `Harbour could not reach the server for ${step}.`;
    case 'timeout':
      return `The server for ${step} took too long to answer. Try again in a moment.`;
    case 'protocol':
      return `The server for ${step} answered in a way Harbour does not understand.`;
  }
}

/** A cheap check before the server is asked: something, an @, a dot in the domain. */
export function looksLikeAddress(text: string): boolean {
  return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(text.trim());
}
