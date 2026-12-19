/**
 * @file DuplicatesPage.tsx
 * @description Duplicates (`/contacts/duplicates`): the groups of cards that share an e-mail address or a number across the Family book and Only mine. Each group shows its cards side by side with what they hold and the book they are in; "Keep this card" merges the others into it (the kept card gains the phones, addresses and e-mail addresses it lacked; the other becomes a tombstone), and "Not the same" stops the pair being suggested again. A stale card (412) says so and reloads.
 * Used by: the `/contacts/duplicates` route, as a lazy chunk.
 */
import { useState } from 'react';
import { toastError, toastSuccess } from '@frameer/components';
import { dismissDuplicate, getCard, mergeCards } from '@/api/contactsApi';
import type { DuplicateGroup } from '@/api/contactsTypes';
import type { Card } from '@/api/davTypes';
import { STAGE_SCROLL, StageCrumb, stageScroll } from '@frameer/shell/parts';
import { requestErrorMessage } from '@/stores/authStore';
import { useContactsStore } from '@/stores/contactsStore';
import { useHouseholdStore, selectPeople } from '@/stores/householdStore';
import { refreshBook } from '@/sync/dav/contactsOperations';
import { SectionPicture } from '@/pictures';
import { CardAvatar, Kicker } from './parts';
import { QuietEmpty } from '@/ui/QuietEmpty';

const BTN = 'h-9 rounded-full border border-[var(--line-2)] px-4 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';

function Group({ group, byId, bookName, busy, onKeep, onDismiss }: { group: DuplicateGroup; byId: ReadonlyMap<string, Card>; bookName: (id: string) => string; busy: boolean; onKeep: (keep: string) => void; onDismiss: () => void }) {
  const people = useHouseholdStore(selectPeople);
  const cards = group.cards.map((id) => byId.get(id)).filter((c): c is Card => c !== undefined);
  return (
    <section aria-label={`Duplicates: ${cards.map((c) => c.name.full).join(' and ')}`} className="flex flex-col gap-3 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] p-4">
      <p className="text-[13px] text-[var(--ink-2)]">Same {group.keys.map((k) => `${k.kind === 'email' ? 'e-mail address' : 'number'} ${k.value}`).join(' and ')}</p>
      <div className="grid grid-cols-2 gap-3 max-sm:grid-cols-1">
        {cards.map((card) => (
          <div key={card.id} className="flex flex-col gap-2 rounded-[var(--radius-list)] bg-[var(--paper-2)] p-3.5">
            <div className="flex items-center gap-2.5">
              <CardAvatar card={card} people={people} />
              <div className="min-w-0">
                <p className="truncate text-sm font-semibold">{card.name.full}</p>
                <p className="text-xs text-[var(--ink-2)]">{bookName(card.book)}</p>
              </div>
            </div>
            <p className="break-words text-[12.5px] text-[var(--ink-2)]">{[...(card.emails ?? []).map((e) => e.value.trim()), ...(card.phones ?? []).map((p) => p.value)].join(' · ') || 'No details'}</p>
            <button type="button" disabled={busy} onClick={() => onKeep(card.id)} className={BTN} aria-label={`Keep this card, ${card.name.full}`}>
              Keep this card
            </button>
          </div>
        ))}
      </div>
      <button type="button" disabled={busy} onClick={onDismiss} className={`${BTN} self-start border-transparent text-[var(--ink-2)]`}>
        Not the same
      </button>
    </section>
  );
}

export function DuplicatesPage() {
  const { cards, books, duplicates } = useContactsStore();
  const [busy, setBusy] = useState(false);
  const byId = new Map(cards.map((c) => [c.id, c]));
  const bookName = (id: string) => books.find((b) => b.id === id)?.name ?? '';

  const after = async () => {
    await Promise.all(books.map((b) => refreshBook(b.id).catch(() => 0)));
    await useContactsStore.getState().loadDuplicates();
  };
  const keep = async (group: DuplicateGroup, keepId: string) => {
    setBusy(true);
    try {
      for (const dropId of group.cards.filter((id) => id !== keepId)) {
        const [kept, dropped] = await Promise.all([getCard(keepId), getCard(dropId)]);
        await mergeCards(kept, dropped);
      }
      toastSuccess('Merged');
    } catch (error) {
      toastError(requestErrorMessage(error, 'Could not merge. One of the cards changed; it has been reloaded.'));
    } finally {
      await after();
      setBusy(false);
    }
  };
  const dismiss = async (group: DuplicateGroup) => {
    setBusy(true);
    try {
      await dismissDuplicate(group.cards);
    } catch (error) {
      toastError(requestErrorMessage(error, 'Could not dismiss that pair'));
    } finally {
      await after();
      setBusy(false);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col" data-testid="duplicates">
      <StageCrumb label="Duplicates" />
      <div {...stageScroll} className={`min-h-0 flex-1 overflow-y-auto ${STAGE_SCROLL}`}>
        <div className="mx-auto flex max-w-[760px] flex-col gap-4 px-8 pb-24 pt-6 max-sm:px-4">
          <header className="flex items-center gap-4">
            <span aria-hidden="true" className="max-sm:hidden"><SectionPicture section="contacts" size={84} /></span>
            <div>
              <h1 className="text-2xl font-[650] tracking-[-0.015em]">Duplicates</h1>
              <p className="text-[13.5px] text-[var(--ink-2)]">Cards that share an e-mail address or a number, in the Family book and in Only mine.</p>
            </div>
          </header>
          {duplicates.length === 0 ? <QuietEmpty section="contacts" size="full" title="No duplicates">Nice and tidy.</QuietEmpty> : <Kicker>{duplicates.length} to look at</Kicker>}
          {duplicates.map((group) => (
            <Group key={group.cards.join('|')} group={group} byId={byId} bookName={bookName} busy={busy} onKeep={(id) => void keep(group, id)} onDismiss={() => void dismiss(group)} />
          ))}
        </div>
      </div>
    </div>
  );
}
