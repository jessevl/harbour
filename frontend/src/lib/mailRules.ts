/**
 * @file mailRules.ts
 * @description The pure part of Rules: what a rule says in words ("Automated and bulk mail → Updates", "From koos@example.org → Inbox", a block "From zoe@example.org → Spam"), the two lists the page shows (the person's own and the Home mailbox's, each in its order) and a rule moved up or down in its list.
 * Used by: the Rules page.
 */
import type { MailRule } from '@/api/mailTypes';

const CHIP_WORDS: Record<string, string> = { inbox: 'Inbox', updates: 'Updates' };
const TO_WORDS = { spam: 'Spam', trash: 'Trash' } as const;

/** "From @vvparkland.example → Inbox"; a built-in rule says what it matches in words. */
export function describeRule(rule: MailRule, folderName: (id: string) => string = () => 'a folder'): string {
  const { match, action } = rule;
  const when =
    [
      match.automated ? 'Automated and bulk mail' : '',
      match.family ? 'Family senders' : '',
      match.from.length ? `From ${match.from.join(', ')}` : '',
      match.listId ? `List ${match.listId}` : '',
      match.subject ? `Subject has “${match.subject}”` : '',
    ]
      .filter(Boolean)
      .join(' · ') || 'Every mail';
  const then = [action.chip ? CHIP_WORDS[action.chip] ?? action.chip : '', action.folder ? `into ${folderName(action.folder)}` : '', action.to ? TO_WORDS[action.to] : ''].filter(Boolean).join(', ');
  return then ? `${when} → ${then}` : when;
}

/** The person's own rules and the Home mailbox's (owner empty), each by its order. */
export function splitRules(rules: readonly MailRule[]): { mine: MailRule[]; home: MailRule[] } {
  const byOrder = (a: MailRule, b: MailRule) => a.order - b.order;
  return { mine: rules.filter((r) => r.owner !== '').sort(byOrder), home: rules.filter((r) => r.owner === '').sort(byOrder) };
}

/** The ids of a list with one rule moved a place up (-1) or down (1); null when it is already at that end. */
export function moveRule(list: readonly MailRule[], id: string, step: 1 | -1): string[] | null {
  const at = list.findIndex((r) => r.id === id);
  const to = at + step;
  if (at < 0 || to < 0 || to >= list.length) return null;
  const ids = list.map((r) => r.id);
  const moved = ids[at];
  const other = ids[to];
  if (moved === undefined || other === undefined) return null;
  ids[to] = moved;
  ids[at] = other;
  return ids;
}
