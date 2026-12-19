/**
 * @file GuestSection.tsx
 * @description The guests of an event in its panel: add people from the Family book or any address with the same suggestions as a mail's To field, remove one with the chip's button, and see each guest's answer (accepted, maybe, declined, no answer yet). A change is one queued patch of the event's attendees; the server sends the invitation, the update or the cancellation by mail when it saves. Someone who may not change the event only reads the answers.
 * Used by: the event panel.
 */
import type { ReactNode } from 'react';
import { PanelSection } from '@frameer/components/ui/PanelSection';
import { guestRecipients, guestsAfter, answerLabel, type Guest } from '@/lib/guests';
import { queuePatch } from '@/sync/dav/operations';
import { RecipientField } from '@/ui/RecipientField';

interface Props {
  /** The stored event's id, and the guests it has now. */
  objectId: string;
  guests: readonly Guest[];
  writable: boolean;
  /** The guests' free and busy under the answers (the panel builds it from the household's calendars). */
  busy?: ReactNode;
}

export function GuestSection({ objectId, guests, writable, busy }: Props) {
  if (!writable && guests.length === 0) return null;
  return (
    <PanelSection title="Guests">
      <div data-testid="guests" className="flex flex-col gap-1.5">
        {writable ? (
          // The section's heading sits above; the field's own label stays for screen readers.
          <div className="rounded-[13px] border border-[var(--line)] bg-[var(--paper-2)] px-3 [&>div]:min-h-10 [&>div]:border-0 [&_label]:sr-only">
            <RecipientField
              label="Guests"
              placeholder="Add a guest"
              value={guestRecipients(guests)}
              onChange={(chips) => {
                const next = guestsAfter(guests, chips);
                void queuePatch(objectId, { scope: 'series', to: { attendees: next }, shown: { attendees: guests } });
              }}
            />
          </div>
        ) : null}
        {guests.length > 0 ? (
          <ul aria-label="Guest answers" className="flex flex-col gap-0.5 px-1 text-[13px]">
            {guests.map((guest) => (
              <li key={guest.email} className="flex items-baseline justify-between gap-3">
                <span className="min-w-0 truncate text-[var(--ink)]">{guest.name || guest.email}</span>
                <span className="flex-shrink-0 text-[var(--ink-2)]">{answerLabel(guest.partstat)}</span>
              </li>
            ))}
          </ul>
        ) : null}
        {guests.length > 0 ? busy : null}
      </div>
    </PanelSection>
  );
}
