/**
 * @file ComposeView.tsx
 * @description Writing a mail on the stage (`/mail/compose/<draft>`): the Inbox with what the other person wrote beside it, and the mail itself (ComposeBody). It saves as you type, says where it is saved in the docked bar, and Undo after Send brings it back here. After Send or Discard a reply or a forward goes back to the thread it answers (where it was started, replyStart's `returnPath`), in the history's place of the compose page; a new mail goes to the Inbox. A phone shows only the mail.
 * Used by: the `/mail/compose/$draftId` route, as a lazy chunk.
 */
import { useCallback, useEffect, useMemo, useRef } from 'react';
import { useNavigate, useParams } from '@tanstack/react-router';
import { ChromeIcon } from '@frameer/components';
import { AppLink } from '@frameer/shell/AppLink';
import { useIsMobile } from '@frameer/shell/useShellMode';
import type { Draft } from '@/api/composeTypes';
import { saveWords } from '@/lib/saveWords';
import { StageCrumb, type StageTool, useStageTools } from '@frameer/shell/parts';
import type { SaveState } from '@/stores/composeSave';
import { useComposeStore } from '@/stores/composeStore';
import { useMailStore } from '@/stores/mailStore';
import { useNavigationBlockerStore } from '@frameer/stores';
import { ComposeBody } from './ComposeBody';
import { returnPath } from './replyStart';
import { MailStatusLine } from './MailStatusLine';
import { ThreadList } from './ThreadList';
import { WroteCard } from './WroteCard';

const INBOX = { kind: 'box', box: 'inbox', chip: 'inbox' } as const;

function crumbOf(draft: Draft): string {
  const first = draft.to[0];
  const person = first && first.home !== '' ? first.members[0] : first;
  const name = person ? person.name || person.address : '';
  // A first name, but not the "De" of "De Rozenhoek nieuwsbrief": a name that opens with an article is used whole.
  const who = /^(de|het|een|the|a|an|la|le|les|el)\s/i.test(name) ? name : (name.split(' ')[0] ?? '');
  if (draft.kind === 'forward') return 'Forward';
  if (draft.kind === 'new') return 'New mail';
  return who ? `Reply to ${who}` : 'Reply';
}

function useComposeTools(draft: Draft | null, save: SaveState, onDiscard: () => void): StageTool[] {
  const words = draft ? saveWords(save, draft) : '';
  return useMemo(
    () =>
      draft
        ? [
            {
              id: 'compose-saved',
              label: 'Saved',
              line: 'journal',
              onClick: () => undefined,
              node: (
                <span role="status" data-testid="compose-saved" className="mr-2 inline-flex items-center gap-1.5 text-[12.5px] text-[var(--ink-2)]">
                  <ChromeIcon name="checkCircle" size={14} />
                  {words}
                </span>
              ),
            },
            {
              id: 'compose-discard',
              label: 'Discard draft',
              line: 'trash',
              onClick: onDiscard,
              node: (
                <button type="button" aria-label="Discard draft" onClick={onDiscard} className="flex h-9 w-9 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
                  <ChromeIcon name="trash" size={20} />
                </button>
              ),
            },
          ]
        : [],
    [draft, words, onDiscard],
  );
}

function Missing() {
  return (
    <div className="px-10 pt-[calc(var(--stage-top)+28px)]" data-testid="draft-missing">
      <p className="text-[15px] font-semibold text-[var(--ink)]">This draft is not there any more</p>
      <p className="mt-1 text-sm text-[var(--ink-2)]">It was sent or discarded, or it is not yours to open.</p>
      <AppLink href="/mail/inbox" className="mt-3 inline-flex h-9 items-center rounded-full border border-[var(--line-2)] px-4 text-[13.5px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
        Back to Mail
      </AppLink>
    </div>
  );
}

/** The route's component: the draft in the path. */
export function ComposeRoute() {
  const { draftId } = useParams({ strict: false });
  return typeof draftId === 'string' ? <ComposeView draftId={draftId} /> : null;
}

function ComposeView({ draftId }: { draftId: string }) {
  const navigate = useNavigate();
  const isMobile = useIsMobile();
  const { draft, status, save } = useComposeStore();

  useEffect(() => {
    void useComposeStore.getState().open(draftId);
    return () => void useComposeStore.getState().close();
  }, [draftId]);
  // Leaving the page inside the app while the last text could not be saved asks first (the shell's NavigationBlocker).
  const unsaved = save === 'failed';
  useEffect(() => {
    useNavigationBlockerStore.getState().setDirty('compose', unsaved);
    return () => useNavigationBlockerStore.getState().clearDirty('compose');
  }, [unsaved]);
  useEffect(() => {
    if (isMobile) return;
    void useMailStore.getState().show(INBOX);
  }, [isMobile]);

  // Where the page goes once the draft is sent or discarded, known before either closes the draft.
  const back = useRef('/mail/inbox');
  useEffect(() => {
    if (draft && draft.id === draftId) back.current = returnPath(draft);
  }, [draft, draftId]);
  const goBack = useCallback(() => {
    const to = back.current;
    void navigate({ to, replace: to !== '/mail/inbox' });
  }, [navigate]);
  const discard = useCallback(() => {
    void useComposeStore.getState().discard().then((ok) => {
      if (ok) goBack();
    });
  }, [goBack]);
  useStageTools(useComposeTools(draft, save, discard));

  const ready = draft && draft.id === draftId;
  return (
    <div className="flex h-full min-h-0 flex-col">
      <StageCrumb label={ready ? crumbOf(draft) : null} />
      <div className="flex min-h-0 flex-1">
        {isMobile ? null : (
          <section aria-label="Inbox" className="flex w-[380px] flex-shrink-0 flex-col border-r border-[var(--line)]">
            <div className="min-h-0 flex-1">
              <ThreadList view={INBOX} openId={ready ? draft.thread : null} phone={false} tools={false} />
            </div>
            {ready && draft.thread ? <WroteCard thread={draft.thread} /> : null}
          </section>
        )}
        {status === 'missing' ? <Missing /> : ready ? <ComposeBody draft={draft} variant="page" onSent={goBack} /> : <p role="status" className="px-8 pt-[calc(var(--stage-top)+28px)] text-sm text-[var(--ink-2)]">Opening your draft…</p>}
      </div>
      <MailStatusLine always />
    </div>
  );
}
