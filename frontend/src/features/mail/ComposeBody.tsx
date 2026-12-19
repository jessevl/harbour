/**
 * @file ComposeBody.tsx
 * @description The mail itself, wherever it is written: To with homes as chips (Cc, Bcc, From and Subject too, or behind one "Details" press in the compact form; text that is not an address becomes a marked chip that Send refuses), the conflict notice when someone else changed the same part of a shared draft, the body in Slate and Literata with its formatting toolbar, attachments (several at a time, each with its progress while it uploads), Free times, the question "Send without an attachment?" when the text mentions a file and none is attached, the send hint and Send with Send later. Send stays usable while a save fails: it saves first and says so when it cannot. One host prop says where it sits: the compose page, the compose window or the inline reply at the foot of a thread. It reads and writes composeStore's open draft; the host opens the draft and says what happens after Send.
 * Used by: the compose page, the compose window and the inline reply.
 */
import { popupOpen } from '@/ui/popupOpen';
import { usePhoneBar } from '@/ui/usePhoneBar';
import { filesDropProps } from '@/lib/dropAttach';
import { splitQuote } from '@/lib/foldQuote';
import { releaseKeys } from '@/lib/keyHold';
import { memo, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { ChromeIcon, Select } from '@frameer/components';
import type { Draft, Recipient } from '@/api/composeTypes';
import type { RecipientSlot } from '@/lib/dnd/payload';
import { addressesOf, sizeLabel } from '@/lib/compose';
import { forgotAttachment } from '@/lib/forgotAttachment';
import { saveWords } from '@/lib/saveWords';
import { sendHint } from '@/lib/sendHint';
import { STAGE_SCROLL, stageScroll } from '@frameer/shell/parts';
import { useShallow } from 'zustand/react/shallow';
import { useComposeStore, type Upload } from '@/stores/composeStore';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { signatureCue } from '@/lib/signatureCue';
import { useHouseholdStore, selectPeople } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';
import { RecipientField } from '@/ui/RecipientField';
import { ComposeEditor, type ComposeEditorHandle } from './ComposeEditor';
import { DraftConflictNotice } from './DraftConflictNotice';
import { ForgotAttachment } from './ForgotAttachment';
import { FreeTimes } from './FreeTimes';
import { SendButton, SendReminderChip, type Later } from './SendButton';

const ICON_BUTTON = 'flex h-9 w-9 max-md:h-11 max-md:w-11 items-center justify-center rounded-full border border-[var(--line-2)] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const ROW = 'flex min-h-12 items-center gap-2.5 border-b border-[var(--line)] py-1.5';
const LABEL = 'w-[52px] flex-shrink-0 text-[13px] text-[var(--ink-2)]';
const LINK_BUTTON = 'rounded px-1 max-md:inline-flex max-md:min-h-11 max-md:min-w-11 max-md:items-center max-md:justify-center outline-none hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

/** Where the mail is written. */
export type ComposeVariant = 'page' | 'window' | 'inline';

const SHELL: Record<ComposeVariant, string> = {
  page: `flex h-full min-w-0 flex-1 flex-col overflow-y-auto px-8 pt-[calc(var(--stage-top)+12px)] max-sm:px-3 ${STAGE_SCROLL}`,
  window: 'flex min-h-0 flex-1 flex-col overflow-y-auto px-4 max-sm:px-3',
  inline: 'flex min-w-0 flex-col rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] px-4 shadow-[var(--shadow-pill)] max-sm:px-3',
};

const CHIP = 'inline-flex h-8 items-center gap-1.5 rounded-full bg-[var(--paper-2)] pl-3 pr-1.5 text-[13px] shadow-[inset_0_0_0_1px_var(--line-2)]';

/** A file on its way: its name and how much has gone, as a bar and in words. */
function UploadChip({ upload }: { upload: Upload }) {
  const percent = upload.size > 0 ? Math.min(100, Math.round((upload.sent / upload.size) * 100)) : 0;
  return (
    <li data-testid="compose-upload" className={`${CHIP} pr-3`}>
      <ChromeIcon name="upload" size={14} />
      {upload.name}
      <span role="progressbar" aria-label={`Attaching ${upload.name}`} aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent} className="h-1.5 w-16 overflow-hidden rounded-full bg-[var(--line-2)]">
        <span className="block h-full bg-[var(--ink-2)]" style={{ width: `${percent}%` }} />
      </span>
      <span className="text-xs tabular-nums text-[var(--ink-2)]">{percent}%</span>
    </li>
  );
}

const Attachments = memo(function Attachments({ attachments: all }: { attachments: Draft['attachments'] }) {
  const uploads = useComposeStore((s) => s.uploads);
  // A picture written into the text is part of it, not an attachment.
  const attachments = all.filter((a) => !a.inline);
  if (attachments.length === 0 && uploads.length === 0) return null;
  return (
    <ul aria-label="Attachments" className="flex flex-wrap gap-2 pb-2">
      {attachments.map((a) => (
        <li key={a.id} data-testid="compose-attachment" className={CHIP}>
          <ChromeIcon name="paperclip" size={14} />
          {a.name}
          <span className="text-xs text-[var(--ink-2)]">{sizeLabel(a.size)}</span>
          <button type="button" aria-label={`Remove ${a.name}`} onClick={() => void useComposeStore.getState().unattach(a.id)} className="flex h-5 w-5 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
            <ChromeIcon name="close" size={12} />
          </button>
        </li>
      ))}
      {uploads.map((u) => (
        <UploadChip key={u.key} upload={u} />
      ))}
    </ul>
  );
});

interface Props {
  draft: Draft;
  variant: ComposeVariant;
  /** The server took the mail (sent or scheduled); the host decides where the person goes next. */
  onSent: () => void;
  /** Throws the draft away. The page has it in the docked bar; the window and the reply show it in the footer. */
  onDiscard?: () => void;
  /** Escape in the inline reply: keeps the draft and folds the card. */
  onEscape?: () => void;
}

/** Whether two drafts differ only in their body: the editor owns the body, so a key that changes nothing else must not draw the whole view again. */
function sameButBody(a: Draft, b: Draft): boolean {
  if (a === b) return true;
  for (const key of Object.keys(a) as (keyof Draft)[]) if (key !== 'body' && a[key] !== b[key]) return false;
  return true;
}

/**
 * Memoised on the draft without its body and on which callbacks exist (their latest versions are kept in refs): every key writes the body to the store, and without this the recipients, the From list, the footer's icons and the send button were drawn again on each one.
 */
export const ComposeBody = memo(ComposeBodyView, (a, b) => a.variant === b.variant && !a.onDiscard === !b.onDiscard && !a.onEscape === !b.onEscape && sameButBody(a.draft, b.draft));

/** One entry of the From picker: an account and, for an alias, its address (the account's own address is ''). */
const fromKey = (account: string, address: string) => `${account}|${address}`;
function fromOfKey(key: string): { account: string; from: string } {
  const at = key.indexOf('|');
  return { account: key.slice(0, at), from: key.slice(at + 1) };
}

/** Under From, when the account has more than one address: which signature the mail carries (an alias with none of its own uses the account's, and it says so). */
function SignatureCue({ account, from, count }: { account: string; from: string; count: number }) {
  const cue = useMailAccountsStore((s) => {
    const found = s.accounts.find((a) => a.id === account);
    return found ? signatureCue(found, from).text : '';
  });
  if (count < 2 || !cue) return null;
  return (
    <p data-testid="signature-cue" className="-mt-0.5 border-b border-[var(--line)] pb-1.5 pl-[62px] text-[12px] text-[var(--ink-2)]">
      {cue}
    </p>
  );
}

function ComposeBodyView({ draft, variant, onSent, onDiscard, onEscape }: Props) {
  const store = useComposeStore.getState();
  // Only what this view draws; the draft's body changes on every key and is not among them.
  const { from, sending, sendError, save, bodyEpoch } = useComposeStore(useShallow((s) => ({ from: s.from, sending: s.sending, sendError: s.sendError, save: s.save, bodyEpoch: s.bodyEpoch })));
  const discard = useRef(onDiscard);
  const escape = useRef(onEscape);
  useEffect(() => {
    discard.current = onDiscard;
    escape.current = onEscape;
  }, [onDiscard, onEscape]);
  const discardNow = useCallback(() => discard.current?.(), []);
  const people = useHouseholdStore(selectPeople);
  const me = useMePerson();
  const tz = useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');
  const editor = useRef<ComposeEditorHandle>(null);
  const file = useRef<HTMLInputElement>(null);
  const photo = useRef<HTMLInputElement>(null);
  const [showCc, setShowCc] = useState(false);
  const [showBcc, setShowBcc] = useState(false);
  const [details, setDetails] = useState(false);
  const compact = variant === 'inline';
  // With no one in To the recipient field has the focus, not the editor: the hold on keys (lib/keyHold) ends here.
  useEffect(() => {
    if (useComposeStore.getState().draft?.to.length === 0) releaseKeys();
  }, []);
  // The compact form keeps Cc, Bcc, From and Subject behind "Details", unless a Cc or Bcc is already filled.
  const more = !compact || details || draft.cc.length > 0 || draft.bcc.length > 0;

  // The host's callback may be a new function on every render; the buttons below must not be, or each key redraws them.
  const sent = useRef(onSent);
  useEffect(() => {
    sent.current = onSent;
  }, [onSent]);
  const sendAsIs = useCallback(async (later?: Later) => {
    if (await useComposeStore.getState().send(later)) sent.current();
  }, []);
  // "Did you forget the attachment?": the person's own words mention a file and none is attached or on its way.
  const [asking, setAsking] = useState<{ reason: string; later?: Later } | null>(null);
  const send = useCallback(
    async (later?: Later) => {
      const { draft: held, uploads } = useComposeStore.getState();
      const reason = held ? forgotAttachment(held.body.text, held.attachments.filter((a) => !a.inline).length + uploads.length) : null;
      if (reason) setAsking({ reason, ...(later ? { later } : {}) });
      else await sendAsIs(later);
    },
    [sendAsIs],
  );
  const sendNow = useCallback(() => void send(), [send]);
  const sendLater = useCallback((later?: Later) => void send(later), [send]);
  const insertText = useCallback((text: string) => editor.current?.insertText(text), []);
  // The editor owns the body once it is open; it is given the draft's body again only when the draft or the epoch changes.
  // It is read from the store, which holds the latest body (the props of a view that skipped drawing may not).
  const draftId = draft.id;
  const initialBody = useMemo(() => {
    const held = useComposeStore.getState().draft;
    return held && held.id === draftId ? held.body : draft.body;
    // bodyEpoch is the signal to read the body again; the props' body is the fallback.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [draftId, bodyEpoch]);
  // A reply opens with the quote folded (phone, desktop, inline reply and window alike), so a click in the reply cannot land inside it;
  // the quote is still sent in full, and "Show quoted text" unfolds it for editing.
  const split = useMemo(() => ((draft.kind === 'reply' || draft.kind === 'reply-all') ? splitQuote(initialBody.html) : null), [draft.kind, initialBody]);
  const editorKey = `${draft.id}:${bodyEpoch}`;
  const [unfold, setUnfold] = useState<{ key: string; html: string } | null>(null);
  const folded = split !== null && unfold?.key !== editorKey;
  const head = useRef('');
  const shownBody = folded ? { text: '', html: split.head } : unfold?.key === editorKey ? { text: '', html: unfold.html } : initialBody;
  const onBody = useCallback(
    (text: string, html: string) => {
      if (folded) head.current = html;
      store.setBody(text, folded ? html + split.quote : html);
    },
    [folded, split, store],
  );
  const pictures = useMemo(() => ({ draft: draftId, add: store.addPicture, attach: (files: File[]) => void store.attach(files) }), [draftId, store]);
  const addresses = useMemo(() => addressesOf([...draft.to, ...draft.cc]), [draft.to, draft.cc]);

  const trailing = compact ? (
    <button type="button" aria-expanded={more} onClick={() => setDetails((d) => !d)} className={`text-[12.5px] text-[var(--ink-2)] ${LINK_BUTTON}`}>
      Details
    </button>
  ) : (
    <span className="flex gap-3 text-[12.5px] text-[var(--ink-2)]">
      <span className="contents max-md:hidden">
      {draft.cc.length === 0 && !showCc ? (
        <button type="button" onClick={() => setShowCc(true)} className={LINK_BUTTON}>
          Cc
        </button>
      ) : null}
      {draft.bcc.length === 0 && !showBcc ? (
        <button type="button" onClick={() => setShowBcc(true)} className={LINK_BUTTON}>
          Bcc
        </button>
      ) : null}
      </span>
      {/* A phone has one plain "Cc" that opens both rows (Bcc is behind it, not beside it). */}
      {(draft.cc.length === 0 && !showCc) || (draft.bcc.length === 0 && !showBcc) ? (
        <button
          type="button"
          data-testid="phone-cc"
          onClick={() => {
            setShowCc(true);
            setShowBcc(true);
          }}
          className={`${LINK_BUTTON} md:!hidden`}
        >
          Cc
        </button>
      ) : null}
    </span>
  );
  usePhoneBar(variant === 'page' ? 'compose' : null);
  const setTo = useCallback((next: Recipient[]) => useComposeStore.getState().edit({ to: next }), []);
  const setCc = useCallback((next: Recipient[]) => useComposeStore.getState().edit({ cc: next }), []);
  const setBcc = useCallback((next: Recipient[]) => useComposeStore.getState().edit({ bcc: next }), []);
  // A contact or address dropped on a field, or a chip moved by drag or by its menu: it goes into that field and out of the one it came from.
  const take = useCallback((person: Recipient, slot: RecipientSlot, from: RecipientSlot | undefined) => {
    const current = useComposeStore.getState().draft;
    if (!current) return;
    const key = person.address.toLowerCase();
    if (current[slot].some((r) => r.address.toLowerCase() === key)) return;
    useComposeStore.getState().edit({ [slot]: [...current[slot], person], ...(from ? { [from]: current[from].filter((r) => r.address.toLowerCase() !== key) } : {}) });
    if (slot === 'cc') setShowCc(true);
    if (slot === 'bcc') setShowBcc(true);
  }, []);

  // A file dropped anywhere on the mail (not only on the text) is attached.
  const dropProps = useMemo(() => filesDropProps((files) => void store.attach(files)), [store]);
  const scroll = variant === 'page' ? stageScroll : {};
  return (
    <article
      aria-label={variant === 'inline' ? 'Your reply' : 'Mail being written'}
      {...scroll}
      className={SHELL[variant]}
      data-testid="compose"
      data-variant={variant}
      {...dropProps}
      onKeyDown={(event) => {
        if (variant === 'inline' && event.key === 'Escape' && !event.defaultPrevented && !popupOpen(event.currentTarget)) escape.current?.();
      }}
    >
      <div className="flex flex-col border-b border-[var(--line)]">
        <RecipientField label="To" value={draft.to} onChange={setTo} trailing={trailing} autoFocus={draft.to.length === 0} slot="to" onTake={take} invalid="chip" />
        {more && (draft.cc.length > 0 || showCc || compact) ? <RecipientField label="Cc" value={draft.cc} onChange={setCc} slot="cc" onTake={take} invalid="chip" /> : null}
        {more && (draft.bcc.length > 0 || showBcc || compact) ? <RecipientField label="Bcc" value={draft.bcc} onChange={setBcc} slot="bcc" onTake={take} invalid="chip" /> : null}
        {more ? (
          <>
            <div className={ROW}>
              <label htmlFor={`compose-from-${variant}`} className={LABEL}>
                From
              </label>
              <Select
                id={`compose-from-${variant}`}
                aria-label="From"
                size="sm"
                className="max-md:!min-h-11"
                value={fromKey(draft.account, draft.from ?? '')}
                onChange={(key) => store.edit(fromOfKey(key))}
                options={from.map((f) => ({ value: fromKey(f.account, f.alias ? f.address : ''), label: f.home ? `Home mailbox · ${f.address}` : `${f.name || 'Me'} · ${f.address}` }))}
              />
            </div>
            <SignatureCue account={draft.account} from={draft.from ?? ''} count={from.filter((f) => f.account === draft.account).length} />
            <div className="flex min-h-12 items-center gap-2.5 py-1.5">
              <label htmlFor={`compose-subject-${variant}`} className={LABEL}>
                Subject
              </label>
              <input id={`compose-subject-${variant}`} value={draft.subject} onChange={(event) => store.edit({ subject: event.target.value })} className="h-9 max-md:h-11 min-w-0 flex-1 bg-transparent text-[15px] max-md:text-base font-semibold text-[var(--ink)] outline-none" />
            </div>
          </>
        ) : null}
      </div>

      <DraftConflictNotice draft={draft.id} />
      <ComposeEditor key={`${editorKey}:${folded}`} ref={editor} initialBody={shownBody} autoFocus={draft.to.length > 0} onChange={onBody} onSend={sendNow} savedReplies pictures={pictures} />
      {folded ? (
        <button type="button" data-testid="show-quote" onClick={() => setUnfold({ key: editorKey, html: (head.current || split.head) + split.quote })} className="mb-2 inline-flex min-h-11 md:min-h-8 items-center gap-1.5 self-start rounded-full border border-[var(--line-2)] px-4 text-[13.5px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          <ChromeIcon name="chevronDown" size={14} />
          Show quoted text
        </button>
      ) : null}
      <Attachments attachments={draft.attachments} />
      {sendError ? (
        <p role="alert" data-testid="send-error" className="mt-3 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper-2)] px-3 py-2 text-[13.5px] text-[var(--ink)]">
          {sendError}
        </p>
      ) : null}

      <SendReminderChip />
      <div className={`${variant === 'inline' ? 'sticky bottom-0 z-[2] rounded-b-[var(--radius-list)] ' : 'sticky bottom-0 mt-auto '}flex flex-wrap items-center gap-2 border-t max-md:gap-1.5 border-[var(--line)] bg-[var(--paper)] py-3.5 max-md:flex-nowrap`}>
        <input
          ref={file}
          type="file"
          multiple
          data-testid="attach-input"
          aria-label="Attach files"
          tabIndex={-1}
          className="sr-only"
          onChange={(event) => {
            const chosen = [...(event.target.files ?? [])];
            if (chosen.length > 0) void store.attach(chosen);
            event.target.value = '';
          }}
        />
        <input
          ref={photo}
          type="file"
          accept="image/*"
          multiple
          data-testid="photo-input"
          aria-label="Choose photos"
          tabIndex={-1}
          className="sr-only"
          onChange={(event) => {
            const chosen = [...(event.target.files ?? [])];
            event.target.value = '';
            if (chosen.length > 0) editor.current?.insertPictures(chosen);
          }}
        />
        <button type="button" aria-label="Photo" title="Add a photo to the text" onClick={() => photo.current?.click()} className={`${ICON_BUTTON} md:hidden`}>
          <ChromeIcon name="image" size={20} />
        </button>
        <button type="button" aria-label="Attach files" title="Attach files" onClick={() => file.current?.click()} className={ICON_BUTTON}>
          <ChromeIcon name="paperclip" size={20} />
        </button>
        <FreeTimes people={people} addresses={addresses} me={me?.id} tz={tz} draft={draft.id} onInsert={insertText} />
        {onDiscard && variant !== 'page' ? (
          <button type="button" aria-label="Discard draft" title="Discard draft" onClick={discardNow} className={ICON_BUTTON}>
            <ChromeIcon name="trash" size={20} />
          </button>
        ) : null}
        <span className="flex-1" />
        {variant === 'page' ? null : (
          <span role="status" data-testid="compose-saved" className="text-[12.5px] text-[var(--ink-2)] max-md:hidden">
            {saveWords(save, draft)}
          </span>
        )}
        <span aria-hidden="true" data-testid="send-hint" className="text-[12.5px] text-[var(--ink-2)] max-md:hidden [@media(hover:none)_and_(pointer:coarse)]:hidden">
          {sendHint()}
        </span>
        <SendButton tz={tz} disabled={sending} onSend={sendLater} />
      </div>
      <ForgotAttachment
        reason={asking?.reason ?? null}
        onClose={() => setAsking(null)}
        onSend={() => {
          const later = asking?.later;
          setAsking(null);
          void sendAsIs(later);
        }}
        onAttach={() => {
          setAsking(null);
          file.current?.click();
        }}
      />
    </article>
  );
}
