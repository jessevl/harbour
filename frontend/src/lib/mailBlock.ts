/**
 * @file mailBlock.ts
 * @description The pure part of Block sender: who a thread's Block blocks (the newest sender who is not the person: the last of the thread's participants not marked `me`, with an address), the words of the menu item ("Block Zoe Zee") and of the question asked first, and whether a rule is a block (a rule `to` spam that matches one address and nothing else), which the Rules page says in words.
 * Used by: features/mail (the thread's menus and the question), stores/mailStore and lib/mailRules.
 */
import type { MailRule, ThreadRow } from '@/api/mailTypes';

export interface BlockTarget {
  address: string;
  /** The name to show: the sender's name, else the address. */
  name: string;
}

/** The sender a Block in this thread blocks, or null when no one else wrote in it. */
export function blockTarget(row: Pick<ThreadRow, 'participants'>): BlockTarget | null {
  for (let i = row.participants.length - 1; i >= 0; i--) {
    const p = row.participants[i];
    if (p && !p.me && p.address) return { address: p.address.toLowerCase(), name: p.name.trim() || p.address };
  }
  return null;
}

/** The question before a block: the title, what it does, and the button. */
export function blockQuestion(target: BlockTarget): { title: string; message: string; confirmLabel: string } {
  const who = target.name === target.address ? target.address : `${target.name} (${target.address})`;
  return {
    title: `Block ${target.name}?`,
    message: `New mail from ${who} goes to Spam from now on, and this conversation moves there now. To unblock, delete the rule “Block ${target.address}” in Rules.`,
    confirmLabel: 'Block',
  };
}

/** A rule Block sender made: to Spam, from one address, nothing else to match. */
export function isBlockRule(rule: MailRule): boolean {
  const m = rule.match;
  return rule.action.to === 'spam' && !rule.builtin && m.from.length === 1 && !m.listId && !m.subject && !m.automated && !m.family;
}
