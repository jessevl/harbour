/**
 * @file PurposePicker.tsx
 * @description What a sign-in sets up (docs/api/connectors.md, Purpose): the calendar, the contacts (keep them at the provider, move them into Harbour, or leave them) and mail where the provider has it. It is three decisions, in a row of checkboxes and one choice, with the one line that says what moving does.
 * Used by: the provider cards of Settings › Connectors.
 */
import type { Purpose } from '@/api/connectorsTypes';
import { Segmented } from '@frameer/components';

export function PurposePicker({ value, onChange, mailLabel }: { value: Purpose; onChange: (value: Purpose) => void; mailLabel?: string }) {
  const box = 'mt-0.5 h-4 w-4 accent-[var(--coral)]';
  return (
    <fieldset className="flex flex-col gap-2.5 rounded-[var(--radius-list)] bg-[var(--paper-2)] px-3.5 py-3" data-testid="purpose">
      <legend className="sr-only">What to set up</legend>
      <p className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]" aria-hidden="true">What to set up</p>
      <label className="flex cursor-pointer items-start gap-2.5 text-[13.5px] max-md:min-h-11 max-md:items-center">
        <input type="checkbox" className={box} checked={value.calendar} onChange={(event) => onChange({ ...value, calendar: event.target.checked })} />
        Calendar, kept in sync both ways
      </label>
      <div className="flex flex-col gap-1.5">
        <span className="text-[13.5px]">Contacts</span>
        <Segmented
          label="Contacts"
          value={value.contacts}
          onChange={(contacts) => onChange({ ...value, contacts })}
          options={[
            { id: 'keep', label: 'Keep a copy' },
            { id: 'move', label: 'Move into Harbour' },
            { id: 'none', label: 'Not now' },
          ]}
        />
        {value.contacts === 'move' ? <span className="text-[12.5px] leading-[1.45] text-[var(--ink-2)]">Harbour copies them into Only mine and never changes the provider’s copy. After the move they live here.</span> : null}
      </div>
      {mailLabel ? (
        <label className="flex cursor-pointer items-start gap-2.5 text-[13.5px] max-md:min-h-11 max-md:items-center">
          <input type="checkbox" className={box} checked={value.mail} onChange={(event) => onChange({ ...value, mail: event.target.checked })} />
          {mailLabel}
        </label>
      ) : null}
    </fieldset>
  );
}

