/**
 * @file MessageBody.tsx
 * @description One message's body in the reader: loaded from the server when shown (reading marks it read at the provider for the account's people; `peek` leaves it), as Literata text for plain mail, or in the sandboxed frame for HTML and for mail with quoted text folded. Above it one quiet line about what was held back ("Pictures off · 1 tracker blocked · Show", then "Pictures on · Hide"), and below it the attachments as downloads. The mail cache can be empty: the server fetches the body from the provider first. A body the server sent is sealed on the device; with no connection the device's copy is shown, and a mail never opened says "Not on this device yet".
 * Used by: the reader (a single mail) and the conversation (the seed's open message).
 */
import { createPortal } from 'react-dom';
import { lazy, Suspense, useEffect, useRef, useState } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { toastError } from '@frameer/components';
import { downloadAttachment, getBody, openPdfInTab, putSenderImages } from '@/api/mailApi';
import type { MessageBody as Body } from '@/api/mailTypes';
import { attachmentKind } from '@/lib/attachmentPreview';
import { noticeLine } from '@/lib/mailSelect';
import { isNetworkError } from '@/sync/engine/utils';
import { dropBody, openBody, sealBody } from '@/sync/mail/deviceMail';
import { dragSourceProps } from '@/lib/dnd/useDnd';
import { LinkedText } from '@/ui/LinkedText';
import { MessageFrame } from './MessageFrame';
import { ImageBar } from './ImageBar';
import { UnsubscribeLine } from './UnsubscribeLine';
import { useDark } from './useDark';

const Preview = lazy(() => import('./AttachmentPreview').then((m) => ({ default: m.AttachmentPreview })));

const CHIP = 'inline-flex h-8 items-center gap-1.5 rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-3 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

function size(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function MessageBody({ message, messageId = '', thread = '', account = '', subject, sender, peek = false, onRead, original = false, onDesigned, unsubscribeSlot = null }: { message: string; messageId?: string; thread?: string; account?: string; subject: string; sender: string; peek?: boolean; onRead?: () => void; original?: boolean; onDesigned?: (designed: boolean) => void; unsubscribeSlot?: HTMLElement | null }) {
  const dark = useDark();
  const [body, setBody] = useState<Body | null>(null);
  const [failed, setFailed] = useState(false);
  /** No connection and no copy on the device. */
  const [missing, setMissing] = useState(false);
  const read = useRef(onRead);
  const onDesignedRef = useRef(onDesigned);
  useEffect(() => {
    read.current = onRead;
    onDesignedRef.current = onDesigned;
  });

  const [tick, setTick] = useState(0);
  /** The part of the picture open in the preview. */
  const [previewing, setPreviewing] = useState<string | null>(null);

  useEffect(() => {
    let live = true;
    getBody(message, { peek, theme: dark && !original ? 'dark' : 'light' }).then(
      (next) => {
        if (!live) return;
        setBody(next);
        onDesignedRef.current?.(next.designed === true);
        setFailed(false);
        setMissing(false);
        if (thread) void sealBody(message, thread, account, next);
        read.current?.();
      },
      async (error: unknown) => {
        if (!isNetworkError(error)) {
          if (typeof error === 'object' && error !== null && 'status' in error && error.status === 404) void dropBody(message);
          if (live) setFailed(true);
          return;
        }
        // No connection: the copy the device sealed when this mail was opened, if there is one.
        const held = await openBody(message);
        if (!live) return;
        if (held) {
          setBody(held);
          setFailed(false);
        } else {
          setMissing(true);
          setFailed(true);
        }
      },
    );
    return () => {
      live = false;
    };
  }, [message, thread, account, peek, dark, original, tick]);

  const allow = async (address: string, images: boolean) => {
    try {
      await putSenderImages(address, images);
    } catch {
      toastError('That could not be saved.');
      return;
    }
    setTick((n) => n + 1);
  };

  if (failed && !body && missing) {
    return (
      <p role="status" data-testid="body-not-on-device" className="text-sm text-[var(--ink-2)]">
        Not on this device yet. <button type="button" className="underline" onClick={() => setTick((n) => n + 1)}>Try again</button>
      </p>
    );
  }
  if (failed && !body) {
    return (
      <p role="status" className="text-sm text-[var(--ink-2)]">
        This mail could not be opened. <button type="button" className="underline" onClick={() => setTick((n) => n + 1)}>Try again</button>
      </p>
    );
  }
  if (!body) return <p role="status" className="text-sm text-[var(--ink-2)]">Opening the mail…</p>;

  const listed = body.attachments.filter((a) => !a.inline);
  const pictures = listed.filter((a) => attachmentKind(a) === 'image');
  // A picture opens in the preview, a PDF in a new tab, anything else downloads.
  const openAttachment = (a: Body['attachments'][number]) => {
    const kind = attachmentKind(a);
    if (kind === 'image') setPreviewing(a.part);
    else if (kind === 'pdf') void openPdfInTab(message, a.part, a.name).catch(() => toastError('That attachment could not be opened.'));
    else void downloadAttachment(message, a.part, a.name).catch(() => toastError('That attachment could not be downloaded.'));
  };
  const notice = noticeLine(body, sender);
  const framed = body.format === 'html' || body.quoted.folded;
  return (
    <div className="flex flex-col gap-3" data-testid="message-body">
      {body.unsubscribe ? (unsubscribeSlot ? createPortal(<UnsubscribeLine message={message} sender={sender} offer={body.unsubscribe} inline />, unsubscribeSlot) : <UnsubscribeLine message={message} sender={sender} offer={body.unsubscribe} />) : null}
      {notice ? <ImageBar notice={notice} onAllow={(address, images) => void allow(address, images)} /> : null}
      {framed ? <MessageFrame html={body.html} height={body.height} title={`Mail: ${subject}`} /> : <LinkedText text={body.text} />}
      {body.attachments.filter((a) => !a.inline).length > 0 ? (
        <ul aria-label="Attachments" className="flex flex-wrap gap-2">
          {body.attachments
            .filter((a) => !a.inline)
            .map((a) => (
              <li key={a.part} {...(messageId ? dragSourceProps({ kind: 'attachment', subject, messageId, name: a.name, account }) : {})}>
                <button type="button" className={CHIP} aria-label={`${attachmentKind(a) === 'download' ? 'Download' : 'Open'} ${a.name}`} onClick={() => openAttachment(a)}>
                  <LineIcon name={attachmentKind(a) === 'download' ? 'download' : attachmentKind(a) === 'image' ? 'photos' : 'open'} size={15} inherit />
                  {a.name} <span className="text-[var(--ink-2)]">{size(a.size)}</span>
                </button>
              </li>
            ))}
        </ul>
      ) : null}
      {previewing !== null && pictures.some((a) => a.part === previewing) ? (
        <Suspense fallback={null}>
          <Preview message={message} pictures={pictures} start={Math.max(0, pictures.findIndex((a) => a.part === previewing))} onClose={() => setPreviewing(null)} />
        </Suspense>
      ) : null}
    </div>
  );
}
