/**
 * @file SignatureEditor.tsx
 * @description The small rich editor of a signature: Bold, Italic, Link, text colour and highlight, size and one picture such as a logo, in the same Slate editor and the same views as a mail. The picture is scaled down to at most 200 KB and kept in the signature's HTML as a data URI (lib/signaturePictures); adding another replaces it. It hands the HTML and the plain text to `onCommit` a moment after the last change (and when it loses focus, when the page is left, hidden or closed), says "Saving…" and "Saved", and says in words when a picture is too big. Opens the HTML as saved (a plain signature from before arrives as paragraphs). A lazy chunk of Settings › Mail accounts.
 * Used by: the signature field.
 */
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { createEditor, Transforms, type BaseEditor, type Descendant } from 'slate';
import { withHistory, type HistoryEditor } from 'slate-history';
import { Editable, ReactEditor, Slate, useSlateSelector, useSlateStatic, withReact } from 'slate-react';
import { ChromeIcon } from '@frameer/components';
import { PictureUnreadable, pictureWidth, sizeToInsert } from '@/lib/pictureScale';
import { bodyOf, nodesOfBody } from '@/lib/richOut';
import type { RichElement, RichText } from '@/lib/richText';
import { dataUri, shrinkForSignature, signatureFromEditor, signatureToEditor } from '@/lib/signaturePictures';
import { ColourMenu } from './ColourMenu';
import { PictureContext, type PictureHost } from './pictureContext';
import { activeLink, formatKey, isBlock, isMarkActive, removeLink, setFileSink, setLink, syncSelection, toggleMark, withRich } from './richEditor';
import { activeAlign, activeColour, activeSize } from './richFormat';
import { imageFiles, insertPicture, isPicture, pictureKey } from './richPicture';
import { KeyboardCatch } from './KeyboardCatch';
import { RichElementView, RichLeafView } from './richViews';
import { SizeAlignMenu } from './SizeAlignMenu';

// Slate interop: the same node shapes as the mail editor (ComposeEditor declares them for the whole program; repeated here so this file stands alone).
declare module 'slate' {
  interface CustomTypes {
    Editor: BaseEditor & ReactEditor & HistoryEditor;
    Element: RichElement;
    Text: RichText;
  }
}

const BTN = 'flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-list)] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] aria-pressed:bg-[var(--paper-2)] aria-pressed:text-[var(--ink)] max-md:h-11 max-md:min-w-11';

interface Props {
  /** The signature's HTML as saved, a picture in it a data URI. */
  initialHtml: string;
  label: string;
  /** Called a moment after the last change, and when the editor loses focus or the page is left, with the signature's HTML (pictures as data URIs) and its plain text. May return the save, so the editor can say "Saved". */
  onCommit: (html: string, text: string) => void | Promise<unknown>;
  /** Called as the words change, with the plain text's letter count. */
  onCount?: (letters: number) => void;
}

function Tools({ onPicture, problem, status }: { onPicture: (files: File[]) => void; problem: string; status: string }) {
  const editor = useSlateStatic();
  const state = useSlateSelector((e) => ({ bold: isMarkActive(e, 'bold'), italic: isMarkActive(e, 'italic'), link: activeLink(e) !== null, color: activeColour(e, 'color'), bg: activeColour(e, 'bg'), size: activeSize(e), align: activeAlign(e) }), (a, b) => JSON.stringify(a) === JSON.stringify(b));
  const [linking, setLinking] = useState(false);
  const [address, setAddress] = useState('');
  const [bad, setBad] = useState(false);
  const picker = useRef<HTMLInputElement>(null);
  const press = (run: () => void) => ({
    onMouseDown: (event: { preventDefault: () => void }) => {
      event.preventDefault();
      syncSelection(editor);
      run();
    },
    onKeyDown: (event: { key: string; preventDefault: () => void }) => {
      if (event.key !== 'Enter' && event.key !== ' ') return;
      event.preventDefault();
      run();
    },
  });
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (setLink(editor, address)) {
      setLinking(false);
      setAddress('');
      ReactEditor.focus(editor);
    } else setBad(true);
  };
  return (
    <div className="border-b border-[var(--line)]">
      <div role="toolbar" aria-label="Signature formatting" className="flex items-center gap-0.5 overflow-x-auto py-1">
        <button type="button" aria-label="Bold" aria-pressed={state.bold} title="Bold" className={BTN} {...press(() => toggleMark(editor, 'bold'))}>
          <ChromeIcon name="bold" size={18} aria-hidden="true" />
        </button>
        <button type="button" aria-label="Italic" aria-pressed={state.italic} title="Italic" className={BTN} {...press(() => toggleMark(editor, 'italic'))}>
          <ChromeIcon name="italic" size={18} aria-hidden="true" />
        </button>
        <button type="button" aria-label="Link" aria-pressed={state.link} title="Link" className={BTN} {...press(() => (state.link ? removeLink(editor) : setLinking(!linking)))}>
          <ChromeIcon name="link" size={18} aria-hidden="true" />
        </button>
        <ColourMenu color={state.color} bg={state.bg} />
        <SizeAlignMenu size={state.size} align={state.align} />
        <button type="button" aria-label="Insert picture" title="Insert a picture (a logo)" className={BTN}
          onMouseDown={(event) => {
            event.preventDefault();
            syncSelection(editor);
            picker.current?.click();
          }}
          onKeyDown={(event) => {
            if (event.key === 'Enter' || event.key === ' ') {
              event.preventDefault();
              picker.current?.click();
            }
          }}
        >
          <ChromeIcon name="image" size={18} aria-hidden="true" />
        </button>
        <input
          ref={picker}
          type="file"
          accept="image/*"
          data-testid="signature-picture-input"
          aria-label="Choose a picture"
          tabIndex={-1}
          className="sr-only"
          onChange={(event) => {
            const chosen = [...(event.target.files ?? [])];
            event.target.value = '';
            if (chosen.length > 0) onPicture(chosen);
          }}
        />
        <span role="status" aria-live="polite" data-testid="signature-save-state" className="ml-auto shrink-0 pl-2 text-xs text-[var(--ink-2)]">
          {status}
        </span>
      </div>
      {linking ? (
        <form onSubmit={submit} className="flex items-center gap-2 pb-1.5">
          <label htmlFor="signature-link" className="text-[13px] text-[var(--ink-2)]">
            Link to
          </label>
          <input id="signature-link" value={address} aria-invalid={bad} onChange={(event) => { setAddress(event.target.value); setBad(false); }} placeholder="example.org" className="h-8 min-w-0 flex-1 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] px-2.5 text-[13.5px] text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:text-base" />
          <button type="submit" className="h-8 rounded-full bg-[var(--coral-strong)] px-3.5 text-[13px] font-semibold text-white outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
            Add link
          </button>
        </form>
      ) : null}
      {bad ? <p role="alert" className="pb-1 text-[12.5px] text-[var(--ink)]">That is not a web or mail address.</p> : null}
      {problem ? <p role="status" className="pb-1 text-[12.5px] text-[var(--ink)]">{problem}</p> : null}
    </div>
  );
}

export function SignatureEditor({ initialHtml, label, onCommit, onCount }: Props) {
  const editor = useMemo(() => withRich(withHistory(withReact(createEditor()))), []);
  const [opened] = useState(() => signatureToEditor(initialHtml));
  const [initial] = useState<Descendant[]>(() => nodesOfBody({ text: '', html: opened.html }));
  const pictures = useMemo(() => opened.pictures, [opened]);
  const [problem, setProblem] = useState('');
  const [status, setStatus] = useState('');
  const dirty = useRef(false);
  const timer = useRef<number | undefined>(undefined);
  const commit = useRef(onCommit);
  useEffect(() => {
    commit.current = onCommit;
  }, [onCommit]);

  const read = useCallback((): { html: string; text: string } => {
    const body = bodyOf(editor.children.filter(isBlock));
    return { html: signatureFromEditor(body.html, pictures), text: body.text };
  }, [editor, pictures]);

  // Hands over what changed since the last hand-over; a no-op when nothing did.
  const flush = useCallback(() => {
    window.clearTimeout(timer.current);
    if (!dirty.current) return;
    dirty.current = false;
    const { html, text } = read();
    setStatus('Saving…');
    void Promise.resolve(commit.current(html, text)).then(
      () => setStatus((now) => (dirty.current ? now : 'Saved')),
      () => setStatus(''),
    );
  }, [read]);

  useEffect(() => {
    const hidden = () => {
      if (document.visibilityState === 'hidden') flush();
    };
    window.addEventListener('beforeunload', flush);
    document.addEventListener('visibilitychange', hidden);
    return () => {
      window.removeEventListener('beforeunload', flush);
      document.removeEventListener('visibilitychange', hidden);
      flush();
    };
  }, [flush]);

  const host = useMemo<PictureHost>(
    () => ({
      draft: '',
      urlOf: (cid) => {
        const uri = pictures.get(cid);
        return uri ? Promise.resolve(uri) : Promise.reject(new Error('no picture'));
      },
      insertFiles: (files) => {
        const file = imageFiles(files)[0];
        if (!file) return;
        void (async () => {
          try {
            const small = await shrinkForSignature(file);
            if (!small) {
              setProblem('That picture is too big for a signature (200 KB). Try a smaller one.');
              return;
            }
            const uri = await dataUri(small);
            // A logo narrower than Small keeps its own size.
            const size = sizeToInsert(await pictureWidth(small), 200, 'small');
            const id = `sigpic${Date.now().toString(36)}`;
            pictures.clear();
            pictures.set(id, uri);
            // One picture: a new one takes the old one's place.
            Transforms.removeNodes(editor, { at: [], match: isPicture });
            insertPicture(editor, { cid: id, alt: file.name.replace(/\.[^.]*$/, '') || 'logo' }, size);
            setProblem('');
          } catch (error) {
            setProblem(error instanceof PictureUnreadable ? 'That file could not be read as a picture.' : 'The picture could not be added.');
          }
        })();
      },
    }),
    [editor, pictures],
  );
  useEffect(() => {
    setFileSink(editor, host.insertFiles);
    return () => setFileSink(editor, null);
  }, [editor, host]);

  return (
    <Slate
      editor={editor}
      initialValue={initial}
      onChange={() => {
        if (!editor.operations.some((op) => op.type !== 'set_selection')) return;
        onCount?.(Array.from(read().text).length);
        dirty.current = true;
        setStatus('');
        window.clearTimeout(timer.current);
        timer.current = window.setTimeout(flush, 700);
      }}
    >
      <PictureContext.Provider value={host}>
        <Tools onPicture={host.insertFiles} problem={problem} status={status} />
        <Editable
          aria-label={label}
          aria-multiline="true"
          placeholder="Added under every mail you write from this account"
          spellCheck
          renderElement={(props) => <RichElementView {...props} />}
          renderLeaf={(props) => <RichLeafView {...props} />}
          onKeyDown={(event) => {
            if (pictureKey(editor, event) || formatKey(editor, event, () => undefined)) event.preventDefault();
          }}
          onBlur={flush}
          data-testid="signature-body"
          className="min-h-[88px] py-2 text-[13.5px] leading-[22px] text-[var(--ink)] outline-none [&_p]:m-0 [&_p]:mb-1.5 max-md:text-base"
        />
        <KeyboardCatch />
      </PictureContext.Provider>
    </Slate>
  );
}
