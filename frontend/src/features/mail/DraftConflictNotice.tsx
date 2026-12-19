/**
 * @file DraftConflictNotice.tsx
 * @description The notice above the body when two people changed the same part of a shared draft at once (compose.md, "Two people on one draft"): "Mila changed the text of this draft at the same time, so Mila’s version is shown." with **Show mine** (this device's version comes back and replaces hers when it saves; the notice then offers hers again), **Copy mine** (this device's text to the clipboard, for the text only) and **OK**. Nobody's words are lost until the person chooses.
 * Used by: ComposeBody.
 */
import { useState } from 'react';
import { conflictWords } from '@/lib/draftMerge';
import { useComposeStore } from '@/stores/composeStore';
import { selectPerson, useHouseholdStore } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';

const BUTTON = 'inline-flex h-8 items-center rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-3 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export function DraftConflictNotice({ draft }: { draft: string }) {
  const conflict = useComposeStore((s) => s.conflict);
  const household = useHouseholdStore((s) => s.household);
  const me = useMePerson();
  const [copied, setCopied] = useState(false);
  if (!conflict || conflict.draft !== draft) return null;
  const who = conflict.by && conflict.by !== me?.id ? (selectPerson(household, conflict.by)?.name.split(' ')[0] ?? 'Someone else') : '';
  const mineText = conflict.mine.body?.text ?? '';
  const copy = () => {
    void navigator.clipboard?.writeText(mineText).then(
      () => setCopied(true),
      () => setCopied(false),
    );
  };
  const theirsLabel = who ? `Show ${who}’s` : 'Show the other';
  return (
    <div role="status" data-testid="draft-conflict" className="mt-3 flex flex-wrap items-center gap-2 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper-2)] px-3 py-2 text-[13.5px] text-[var(--ink)]">
      <p className="min-w-0 flex-1 basis-[240px]">{conflictWords(conflict.fields, who, conflict.showing)}</p>
      <button type="button" className={BUTTON} onClick={() => useComposeStore.getState().swapConflict()}>
        {conflict.showing === 'theirs' ? 'Show mine' : theirsLabel}
      </button>
      {mineText && conflict.showing === 'theirs' ? (
        <button type="button" className={BUTTON} onClick={copy}>
          {copied ? 'Copied' : 'Copy mine'}
        </button>
      ) : null}
      <button type="button" className={BUTTON} onClick={() => useComposeStore.getState().dismissConflict()}>
        OK
      </button>
    </div>
  );
}
