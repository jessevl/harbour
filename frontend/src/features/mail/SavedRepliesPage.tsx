/**
 * @file SavedRepliesPage.tsx
 * @description Saved replies (`/mail/replies`): the text a person writes often, ready to put into a mail from the compose toolbar ("Insert a saved reply"). Two lists, each by name: **Yours** (only you see them) and **Home mailbox** (shared by the adults; any of them changes or deletes one). **New saved reply** and **Edit** open the form in place: a name, the text in the compose editor (bold, lists, links and the rest of the compose set, kept as rich text), and "Share with the Home mailbox"; Cmd or Ctrl+Enter saves, as it sends a mail. Delete asks first. What the server refuses is said under the form.
 * Used by: the `/mail/replies` route.
 */
import { useEffect, useId, useState } from 'react';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { STAGE_SCROLL, StageCrumb, stageScroll } from '@frameer/shell/parts';
import type { SavedReply } from '@/api/mailSavedApi';
import { useSavedReplyStore } from '@/stores/savedReplyStore';
import { QuietEmpty } from '@/ui/QuietEmpty';
import { ComposeEditor } from './ComposeEditor';

const BUTTON = 'h-8 max-md:h-11 max-md:min-w-11 rounded-full border border-[var(--line-2)] px-3 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';
const PRIMARY = 'h-8 max-md:h-11 rounded-full bg-[var(--coral-strong)] px-3.5 text-[13px] font-semibold text-white outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';
const EMPTY_BODY = { text: '', html: '' };

/** The form of a new saved reply (no `reply`) or of one being changed. */
function ReplyForm({ reply, onDone }: { reply?: SavedReply; onDone: () => void }) {
  const id = useId();
  const [name, setName] = useState(reply?.name ?? '');
  const [shared, setShared] = useState(reply?.shared ?? false);
  const [body, setBody] = useState(reply?.body ?? EMPTY_BODY);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const save = async () => {
    if (busy) return;
    if (name.trim() === '') return setError('Give the reply a name.');
    if (body.text.trim() === '') return setError('Write the reply first.');
    setBusy(true);
    const store = useSavedReplyStore.getState();
    const failed = reply ? await store.update(reply.id, { name, body, shared }) : await store.create({ name, body, shared });
    setBusy(false);
    if (failed) setError(failed);
    else onDone();
  };

  return (
    <form
      aria-label={reply ? `Edit ${reply.name}` : 'New saved reply'}
      onSubmit={(event) => {
        event.preventDefault();
        void save();
      }}
      className="flex flex-col gap-3 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] p-4"
    >
      <label htmlFor={`${id}-name`} className="text-[13px] font-medium text-[var(--ink)]">
        Name
      </label>
      <input
        id={`${id}-name`}
        value={name}
        maxLength={100}
        placeholder="Thanks, see you then"
        onChange={(event) => {
          setName(event.target.value);
          setError('');
        }}
        className="h-9 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] px-2.5 text-[13.5px] text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11 max-md:text-base"
      />
      <div className="rounded-[var(--radius-list)] border border-[var(--line-2)] px-3">
        <ComposeEditor
          initialBody={reply?.body ?? EMPTY_BODY}
          label="The reply’s text"
          placeholder="Write the reply"
          onChange={(text, html) => {
            setBody({ text, html });
            setError('');
          }}
          onSend={() => void save()}
        />
      </div>
      <label className="flex items-center gap-2 text-[13px] text-[var(--ink)] max-md:min-h-11">
        <input type="checkbox" checked={shared} onChange={(event) => setShared(event.target.checked)} />
        Share with the Home mailbox (the other adults can use and change it)
      </label>
      {error ? (
        <p role="alert" className="text-[13px] text-[var(--ink)]">
          {error}
        </p>
      ) : null}
      <div className="flex gap-2">
        <button type="submit" disabled={busy} className={PRIMARY}>
          {reply ? 'Save' : 'Add'}
        </button>
        <button type="button" onClick={onDone} className={BUTTON}>
          Cancel
        </button>
      </div>
    </form>
  );
}

function ReplyList({ title, replies, editing, onEdit }: { title: string; replies: SavedReply[]; editing: string; onEdit: (id: string) => void }) {
  if (replies.length === 0) return null;
  const remove = (reply: SavedReply) =>
    useConfirmStore.getState().requestConfirm({
      title: `Delete ${reply.name}?`,
      message: reply.shared ? 'It goes for every adult of the Home mailbox.' : 'Mail you wrote with it keeps its text.',
      confirmLabel: 'Delete',
      variant: 'danger',
      onConfirm: () => void useSavedReplyStore.getState().remove(reply.id),
    });
  return (
    <section aria-label={title} className="flex flex-col gap-2">
      <h2 className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">{title}</h2>
      <ul className="rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)]">
        {replies.map((reply) =>
          editing === reply.id ? (
            <li key={reply.id} className="border-b border-[var(--line)] p-2 last:border-b-0">
              <ReplyForm reply={reply} onDone={() => onEdit('')} />
            </li>
          ) : (
            <li key={reply.id} data-testid="saved-reply" className="flex flex-wrap items-center gap-2 border-b border-[var(--line)] px-3.5 py-3 last:border-b-0">
              <div className="min-w-0 flex-1 max-sm:basis-full">
                <p className="truncate text-sm font-medium text-[var(--ink)]">{reply.name}</p>
                <p className="truncate text-[12.5px] text-[var(--ink-2)]">{reply.body.text.replace(/\s+/g, ' ')}</p>
              </div>
              <button type="button" onClick={() => onEdit(reply.id)} aria-label={`Edit ${reply.name}`} className={BUTTON}>
                Edit
              </button>
              <button type="button" onClick={() => remove(reply)} aria-label={`Delete ${reply.name}`} className={BUTTON}>
                Delete
              </button>
            </li>
          ),
        )}
      </ul>
    </section>
  );
}

export function SavedRepliesPage() {
  const { replies, loaded, failed } = useSavedReplyStore();
  // '' when no form is open, 'new' for a new reply, else the id of the reply being changed.
  const [editing, setEditing] = useState('');
  useEffect(() => {
    void useSavedReplyStore.getState().load(true);
  }, []);
  const mine = replies.filter((r) => !r.shared);
  const shared = replies.filter((r) => r.shared);

  return (
    <section aria-label="Saved replies" {...stageScroll} className={`h-full overflow-y-auto ${STAGE_SCROLL}`}>
      <StageCrumb label="Saved replies" />
      <div className="mx-auto flex max-w-[720px] flex-col gap-4 px-8 pb-24 pt-7 max-sm:px-4">
        <h1 className="max-md:sr-only text-2xl font-[650] tracking-[-0.015em] text-[var(--ink)]">Saved replies</h1>
        <p className="text-[13.5px] text-[var(--ink-2)]">Text you write often, ready to put into a mail with “Insert a saved reply” in the formatting bar. Yours are yours alone; the Home mailbox’s are shared, and any adult can change them.</p>
        {editing === 'new' ? (
          <ReplyForm onDone={() => setEditing('')} />
        ) : (
          <div>
            <button type="button" onClick={() => setEditing('new')} className={PRIMARY}>
              New saved reply
            </button>
          </div>
        )}
        {failed ? (
          <p role="status" className="text-sm text-[var(--ink-2)]">
            The saved replies could not be loaded. Try again in a moment.
          </p>
        ) : null}
        {!loaded ? (
          <p role="status" className="text-sm text-[var(--ink-2)]">
            Loading the saved replies…
          </p>
        ) : null}
        {loaded && !failed && replies.length === 0 && editing !== 'new' ? (
          <QuietEmpty section="mail" size="full" title="No saved replies yet">
            Write a reply you send often once, and put it into any mail from then on.
          </QuietEmpty>
        ) : null}
        <ReplyList title="Yours" replies={mine} editing={editing} onEdit={setEditing} />
        <ReplyList title="Home mailbox" replies={shared} editing={editing} onEdit={setEditing} />
      </div>
    </section>
  );
}
