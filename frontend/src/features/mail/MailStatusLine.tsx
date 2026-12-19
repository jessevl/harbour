/**
 * @file MailStatusLine.tsx
 * @description The line at the foot of Mail: "1 draft · 1 scheduled for Monday 07:30". On the compose screen it is always there; elsewhere in Mail it shows only while a draft, a scheduled mail or a mail that did not go exists, so a quiet mailbox stays quiet. Frameer's `StageStatus` draws it, a polite live region.
 * Used by: the mail page, the compose view and the drafts and scheduled pages.
 */
import { StageStatus } from '@frameer/shell/parts';
import { mailStatusParts } from '@/lib/compose';
import { nowIn } from '@/lib/calendarDates';
import { useComposeStore } from '@/stores/composeStore';
import { useHouseholdStore } from '@/stores/householdStore';

export function MailStatusLine({ always = false }: { always?: boolean }) {
  const drafts = useComposeStore((s) => s.drafts.length);
  const outbox = useComposeStore((s) => s.outbox);
  const tz = useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');
  const compose = mailStatusParts(drafts, outbox, nowIn(tz).date);
  if (compose.length === 0 && !always) return null;
  return <StageStatus parts={compose} testId="mail-status" />;
}
