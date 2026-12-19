/**
 * @file mailPaneModel.test.ts
 * @description The mail sidebar's pure parts: the folder tree folds under its parents, the path to a folder, pins that add their account when two names clash, "Find a folder" across accounts, and the words for hidden accounts.
 */
import { describe, expect, it } from 'vitest';
import type { MailAccount, MailFolder } from '@/api/mailTypes';
import { FIND_AFTER, ancestorsOf, findFolders, folderTotal, folderTree, hiddenWords, pinRows } from './mailPaneModel';

function account(id: string, name: string, over: Partial<MailAccount> = {}): MailAccount {
  return { id, address: `${id}@harbour.test`, name, owner: 'u', home: false, protocol: 'imap', auth: 'password', imap: null, smtp: null, state: 'ok', error: '', lastSyncAt: '', progress: null, lan: false, signature: '', signatureHtml: '', aliases: [], ...over };
}

function folder(id: string, acc: string, name: string, parent = '', role: MailFolder['role'] = ''): MailFolder {
  return { id, account: acc, path: name, name, role, indexed: true, count: 1, parent };
}

describe('folderTree', () => {
  const list = [folder('i', 'a', 'INBOX', '', 'inbox'), folder('s', 'a', 'School'), folder('s1', 'a', 'Trips', 's'), folder('s2', 'a', 'Parents', 's1'), folder('o', 'a', 'Orphan', 'gone')];

  it('shows subfolders only under an open parent', () => {
    expect(folderTree(list, {}).map((r) => [r.folder.id, r.depth, r.hasChildren, r.open])).toEqual([['i', 0, false, false], ['s', 0, true, false], ['o', 0, false, false]]);
    expect(folderTree(list, { s: true }).map((r) => r.folder.id)).toEqual(['i', 's', 's1', 'o']);
    expect(folderTree(list, { s: true, s1: true }).map((r) => [r.folder.id, r.depth])).toEqual([['i', 0], ['s', 0], ['s1', 1], ['s2', 2], ['o', 0]]);
  });

  it('names the parents above a folder, nearest last', () => {
    expect(ancestorsOf(list, 's2')).toEqual(['s', 's1']);
    expect(ancestorsOf(list, 'i')).toEqual([]);
    expect(ancestorsOf(list, 'nope')).toEqual([]);
  });
});

describe('pinRows', () => {
  const accounts = [account('a', 'Jelle'), account('w', 'Work')];
  const folders = { a: [folder('r1', 'a', 'Receipts'), folder('x', 'a', 'Trips')], w: [folder('r2', 'w', 'Receipts')] };

  it('keeps the order pinned and adds the account only where a name clashes', () => {
    expect(pinRows(['r2', 'x', 'r1'], accounts, folders).map((r) => r.label)).toEqual(['Receipts · Work', 'Trips', 'Receipts · Jelle']);
    expect(pinRows(['r1', 'x'], accounts, folders).map((r) => r.label)).toEqual(['Receipts', 'Trips']);
  });

  it('leaves out a pin whose folder is not known', () => {
    expect(pinRows(['gone', 'x'], accounts, folders).map((r) => r.folder.id)).toEqual(['x']);
  });
});

describe('Find a folder', () => {
  const accounts = [account('a', 'Jelle'), account('w', 'Work')];
  const folders = { a: [folder('1', 'a', 'Receipts'), folder('2', 'a', 'Café')], w: [folder('3', 'w', 'receipts 2025')] };

  it('matches across accounts, ignoring case and accents', () => {
    expect(findFolders('RECEIPT', accounts, folders).map((f) => [f.folder.id, f.account.id])).toEqual([['1', 'a'], ['3', 'w']]);
    expect(findFolders('cafe', accounts, folders).map((f) => f.folder.id)).toEqual(['2']);
    expect(findFolders('  ', accounts, folders)).toEqual([]);
  });

  it('counts the folders of the visible accounts against the threshold', () => {
    expect(FIND_AFTER).toBe(20);
    expect(folderTotal(accounts, folders)).toBe(3);
    expect(folderTotal([accounts[1] as MailAccount], folders)).toBe(1);
  });
});

describe('hiddenWords', () => {
  it('counts in words', () => {
    expect(hiddenWords(1)).toBe('1 hidden account');
    expect(hiddenWords(2)).toBe('2 hidden accounts');
  });
});
