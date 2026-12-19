/**
 * @file AttachmentPreview.tsx
 * @description The picture preview of a mail's attachments: a dialog with one picture, its name and "2 of 5", Previous and Next (the arrow keys step too), Download and Close (Escape). The bytes come through `pictureBlob` with the person's token and are shown from a blob URL, which is freed when the picture changes or the dialog closes. A picture that cannot be fetched or is not one says so in the dialog instead of an empty frame. A lazy chunk: it is loaded the first time a picture is opened.
 * Used by: MessageBody.
 */
import { useEffect, useState } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { Modal, toastError } from '@frameer/components';
import { downloadAttachment, pictureBlob } from '@/api/mailApi';
import type { Attachment } from '@/api/mailTypes';
import { previewKey } from '@/lib/attachmentPreview';

const BTN = 'inline-flex h-9 items-center gap-1.5 rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-3 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-40';

export function AttachmentPreview({ message, pictures, start, onClose }: { message: string; pictures: readonly Attachment[]; start: number; onClose: () => void }) {
  const [index, setIndex] = useState(start);
  const current = pictures[index];
  const [shown, setShown] = useState<{ part: string; url: string | null } | null>(null);

  useEffect(() => {
    if (!current) return;
    let live = true;
    let url = '';
    pictureBlob(message, current.part).then(
      (blob) => {
        url = URL.createObjectURL(blob);
        if (live) setShown({ part: current.part, url });
        else URL.revokeObjectURL(url);
      },
      () => live && setShown({ part: current.part, url: null }),
    );
    return () => {
      live = false;
      if (url) URL.revokeObjectURL(url);
    };
  }, [message, current]);

  // On the document, so the arrows work whichever button of the dialog has the focus.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      const to = previewKey(event.key, index, pictures.length);
      if (to === null) return;
      event.preventDefault();
      setIndex(to);
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [index, pictures.length]);

  if (!current) return null;
  const step = (to: number) => setIndex(to);

  return (
    <Modal isOpen onClose={onClose} title={current.name} size="lg">
      <div className="flex flex-col gap-3" data-testid="attachment-preview">
        <div className="flex min-h-[200px] items-center justify-center rounded-[var(--radius-list)] bg-[var(--paper-3)] p-2">
          {shown && shown.part === current.part && shown.url === null ? (
            <p role="status" className="text-sm text-[var(--ink-2)]">This picture could not be shown. Download it instead.</p>
          ) : shown && shown.part === current.part && shown.url ? (
            <img src={shown.url} alt={current.name} className="max-h-[70vh] max-w-full object-contain" />
          ) : (
            <p role="status" className="text-sm text-[var(--ink-2)]">Opening the picture…</p>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button type="button" className={BTN} disabled={index === 0} onClick={() => step(index - 1)}>
            Previous
          </button>
          <span className="text-[13px] tabular-nums text-[var(--ink-2)]" aria-live="polite">
            {index + 1} of {pictures.length}
          </span>
          <button type="button" className={BTN} disabled={index === pictures.length - 1} onClick={() => step(index + 1)}>
            Next
          </button>
          <span className="flex-1" />
          <button type="button" className={BTN} onClick={() => void downloadAttachment(message, current.part, current.name).catch(() => toastError('That attachment could not be downloaded.'))}>
            <LineIcon name="download" size={15} inherit />
            Download
          </button>
        </div>
      </div>
    </Modal>
  );
}
