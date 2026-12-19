/**
 * @file NewGuests.tsx
 * @description The Guests field of a new event (the panel and the phone sheet): the same suggestions as a mail's To field, and the people chosen are invited when the event is created (the server sends the invitations when it saves, as it does for a guest added later). Nothing is stored until Create.
 * Used by: the new-event panel and the phone's new-event sheet.
 */
import { guestRecipients, guestsAfter, type Guest } from '@/lib/guests';
import { RecipientField } from '@/ui/RecipientField';

interface Props {
  value: readonly Guest[];
  onChange: (guests: Guest[]) => void;
}

export function NewGuests({ value, onChange }: Props) {
  return (
    <div data-testid="new-guests" className="min-w-0 rounded-[13px] border border-[var(--line)] bg-[var(--paper-2)] px-3 [&>div]:min-h-10 [&>div]:border-0 [&_label]:sr-only">
      <RecipientField label="Guests" placeholder="Add a guest" value={guestRecipients(value)} onChange={(chips) => onChange(guestsAfter(value, chips))} />
    </div>
  );
}
