/**
 * @file PictureElement.tsx
 * @description A picture in the compose editor's text: shown at its size (Small 200 px, Medium 400 px, Full width, or Original size: its own pixels, never stretched), outlined when selected (the picture of a signature block is not: a press on it leaves the cursor in the person's text, see ComposeEditor), with a small floating toolbar over it then (Small, Medium, Full width, Original size, Remove; icon buttons that keep the selection). The bytes come from the draft (stores/draftPictures); while they load, or when they cannot be fetched, the frame says so instead of staying empty.
 * Used by: ComposeEditor.
 */
import { useEffect, useState, type MouseEvent } from 'react';
import { ReactEditor, useFocused, useSelected, useSlateStatic, type RenderElementProps } from 'slate-react';
import { ChromeIcon } from '@frameer/components';
import type { PictureSize } from '@/lib/richText';
import { pictureUrl } from '@/stores/draftPictures';
import { usePictureHost } from './pictureContext';
import { isSignaturePicture, removePicture, setPictureSize } from './richPicture';

const SIZES: Array<{ size: PictureSize; label: string; mark: string }> = [
  { size: 'small', label: 'Small', mark: 'S' },
  { size: 'medium', label: 'Medium', mark: 'M' },
  { size: 'full', label: 'Full width', mark: 'L' },
  { size: 'natural', label: 'Original size', mark: '1:1' },
];

const WIDTH: Record<PictureSize, string | undefined> = { small: '200px', medium: '400px', full: '100%', natural: undefined };

const TOOL = 'flex h-8 min-w-8 items-center justify-center rounded-full px-1.5 text-[12.5px] font-semibold text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] aria-pressed:bg-[var(--paper-2)] aria-pressed:text-[var(--ink)] max-md:h-10 max-md:min-w-10';

export function PictureElement({ attributes, children, element }: RenderElementProps) {
  const editor = useSlateStatic();
  const selected = useSelected();
  const focused = useFocused();
  const host = usePictureHost();
  // What the last fetch said, and for which picture (a picture that changes under the element is loading again).
  const [got, setGot] = useState<{ id: string; url: string } | null>(null);
  const pic = element.type === 'image' ? element : null;
  const cid = pic?.cid ?? '';
  const draft = host?.draft ?? '';
  const id = `${draft}/${cid}`;

  useEffect(() => {
    let live = true;
    if (!cid || (!draft && !host?.urlOf)) return;
    (host?.urlOf ? host.urlOf(cid) : pictureUrl(draft, cid)).then(
      (url) => live && setGot({ id, url }),
      () => live && setGot({ id, url: '' }),
    );
    return () => {
      live = false;
    };
  }, [draft, cid, id, host]);
  const mine = got?.id === id ? got : null;
  const src = mine?.url ?? '';
  const failed = mine !== null && mine.url === '';

  if (!pic) return <div {...attributes}>{children}</div>;
  const act = (event: MouseEvent, run: () => void) => {
    // Pressing a tool must not move the selection off the picture.
    event.preventDefault();
    run();
  };
  const path = () => ReactEditor.findPath(editor, element);
  return (
    <div {...attributes} className="my-1" data-testid="compose-picture" data-size={pic.size}>
      <div contentEditable={false} className="relative inline-block max-w-full align-top" style={{ width: WIDTH[pic.size] }}>
        {src ? (
          <img src={src} alt={pic.alt} draggable={false} className={`block h-auto ${pic.size === 'natural' ? 'w-auto' : 'w-full'} max-w-full rounded-[var(--radius-list)] ${selected ? 'outline outline-2 outline-offset-2 outline-[var(--coral-line)]' : ''}`} />
        ) : (
          <span role={failed ? 'alert' : 'status'} className="flex h-24 w-full items-center justify-center rounded-[var(--radius-list)] border border-dashed border-[var(--line-2)] px-3 text-center text-[13px] text-[var(--ink-2)]">
            {failed ? `“${pic.alt || 'The picture'}” could not be loaded.` : 'Loading the picture…'}
          </span>
        )}
        {selected && focused && !isSignaturePicture(editor, path()) ? (
          <div role="toolbar" aria-label="Picture" className="absolute left-2 top-2 z-[2] flex items-center gap-0.5 rounded-full border border-[var(--line-2)] bg-[var(--paper)] p-0.5 shadow-[var(--shadow-pill)]" data-testid="picture-toolbar">
            {SIZES.map((s) => (
              <button key={s.size} type="button" aria-label={s.label} title={s.label} aria-pressed={pic.size === s.size} onMouseDown={(event) => act(event, () => setPictureSize(editor, path(), s.size))} className={TOOL}>
                {s.mark}
              </button>
            ))}
            <span aria-hidden="true" className="mx-0.5 h-5 w-px bg-[var(--line-2)]" />
            <button type="button" aria-label="Remove picture" title="Remove picture" onMouseDown={(event) => act(event, () => removePicture(editor, path()))} className={TOOL}>
              <ChromeIcon name="trash" size={16} aria-hidden="true" />
            </button>
          </div>
        ) : null}
      </div>
      {children}
    </div>
  );
}
