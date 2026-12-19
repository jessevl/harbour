/**
 * @file ComposeEditor.tsx
 * @description The body of a mail in Slate, in Literata: rich text in the compose set (bold, italic, underline, strikethrough, links, one heading, bulleted and numbered lists nested up to four levels, quotes) from the toolbar above it and the usual shortcuts (Cmd or Ctrl with B, I, U, K, Z, Shift+Z, Shift+X, [, ], and with Shift 7, 8 and 9; Tab and Shift+Tab inside a list; "- ", "1. ", "> " and "## " at the start of a line), with undo and redo (slate-history). It opens the draft's HTML (else its text), hands the store the canonical HTML and the plain text on every change, and reads a paste through the compose set. Slate's typings are extended here with the editor's node shapes from lib/richText. Pictures (pasted, dropped or chosen) are made into inline pictures of the draft and shown by PictureElement. A handle lets the compose view insert text at the cursor (the free times). Cmd or Ctrl and Enter send.
 * Used by: the compose body (a mail, with "Insert a saved reply") and the Saved replies page (a saved reply's text).
 */
import { releaseKeys } from '@/lib/keyHold';
import { forwardRef, memo, useCallback, useEffect, useImperativeHandle, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { createEditor, Editor, Transforms, type BaseEditor } from 'slate';
import { withHistory, type HistoryEditor } from 'slate-history';
import { Editable, ReactEditor, Slate, withReact, type RenderElementProps, type RenderLeafProps } from 'slate-react';
import { bodyOf, nodesOfBody } from '@/lib/richOut';
import type { RichElement, RichText } from '@/lib/richText';
import { pictureWidth, sizeToInsert } from '@/lib/pictureScale';
import { ComposeToolbar } from './ComposeToolbar';
import { PictureContext, type PictureHost } from '@/ui/rich/pictureContext';
import { KeyboardCatch } from '@/ui/rich/KeyboardCatch';
import { RichElementView, RichLeafView } from '@/ui/rich/richViews';
import { formatKey, isBlock, listTab, setFileSink, withRich } from '@/ui/rich/richEditor';
import { imageFiles, insertPicture, isPicture, leaveSignaturePicture, otherFiles, pictureKey } from '@/ui/rich/richPicture';

// Slate interop: its typings are extended through module augmentation, which is the only way to give the editor our own node shapes.
declare module 'slate' {
  interface CustomTypes {
    Editor: BaseEditor & ReactEditor & HistoryEditor;
    Element: RichElement;
    Text: RichText;
  }
}

export interface ComposeEditorHandle {
  insertText: (text: string) => void;
  focus: () => void;
  /** Pictures into the text at the caret (where it was left, when the button that asks is outside the editor). */
  insertPictures: (files: File[]) => void;
}

interface Props {
  initialBody: { text: string; html: string };
  onChange: (text: string, html: string) => void;
  onSend: () => void;
  /** Puts the cursor at the top, above the quoted original, as a reply is written. */
  autoFocus?: boolean;
  /** The toolbar offers "Insert a saved reply" (a mail; not the editor of a saved reply). */
  savedReplies?: boolean;
  /** Pictures in the text: the draft that holds them, how one is added (scaled and uploaded; null when it could not be) and how other files are attached. Left out, the editor takes no pictures (a saved reply). */
  pictures?: { draft: string; add: (file: File) => Promise<{ cid: string; alt: string } | null>; attach: (files: File[]) => void };
  /** The text field's name for assistive technology. */
  label?: string;
  placeholder?: string;
}


/** Memoised: the compose view draws again on every key (the store's draft changes), and the editor, which already drew that key, must not draw twice. */
export const ComposeEditor = memo(forwardRef<ComposeEditorHandle, Props>(function ComposeEditor({ initialBody, onChange, onSend, autoFocus = false, savedReplies = false, pictures, label = 'Message', placeholder = 'Write your message' }, ref) {
  const editor = useMemo(() => withRich(withHistory(withReact(createEditor()))), []);
  const hold = useRef(pictures);
  useEffect(() => {
    hold.current = pictures;
  }, [pictures]);
  const draft = pictures?.draft;
  const host = useMemo<PictureHost | null>(() => {
    if (!draft) return null;
    const insertFiles = (files: File[]) => {
      const now = hold.current;
      if (!now) return;
      const rest = otherFiles(files);
      if (rest.length > 0) now.attach(rest);
      const found = imageFiles(files);
      if (found.length === 0) return;
      // Where the cursor was when they came: the pictures land there even if it moves while they upload.
      const ref = editor.selection ? Editor.rangeRef(editor, editor.selection, { affinity: 'inward' }) : null;
      void (async () => {
        for (const file of found) {
          const width = await pictureWidth(file);
          const pic = await now.add(file);
          if (!pic) continue;
          try {
            if (ref?.current) Transforms.select(editor, ref.current);
            insertPicture(editor, pic, sizeToInsert(width, 400, 'medium'));
            if (ref && editor.selection) ref.current = editor.selection;
          } catch {
            // The editor closed while the picture was on its way.
          }
        }
        ref?.unref();
      })();
    };
    return { draft, insertFiles };
  }, [draft, editor]);
  useEffect(() => {
    setFileSink(editor, host ? host.insertFiles : null);
    return () => setFileSink(editor, null);
  }, [editor, host]);
  // Read once: the editor owns the body from here; later saves must not re-read it under the cursor.
  const [initial] = useState(() => nodesOfBody(initialBody));
  const [linking, setLinking] = useState(false);

  useEffect(() => {
    if (!autoFocus) return;
    Transforms.select(editor, Editor.start(editor, []));
    ReactEditor.focus(editor);
    // Keys typed while the draft was being made were kept from the list's shortcuts (lib/keyHold): they are the first
    // words. Slate defers the focus while the select above is pending, so they are taken only once the editor really
    // has it; ended earlier, the hold would let the next keys reach the list.
    let frame = 0;
    let tries = 0;
    const take = () => {
      if (!ReactEditor.isFocused(editor) && tries++ < 30) {
        frame = requestAnimationFrame(take);
        return;
      }
      const typed = releaseKeys();
      if (typed) Editor.insertText(editor, typed);
    };
    take();
    return () => cancelAnimationFrame(frame);
  }, [editor, autoFocus]);

  useImperativeHandle(ref, () => ({
    insertText: (text) => {
      if (!editor.selection) Transforms.select(editor, Editor.end(editor, []));
      Editor.insertText(editor, text);
      ReactEditor.focus(editor);
    },
    focus: () => ReactEditor.focus(editor),
    insertPictures: (files) => host?.insertFiles(files),
  }), [editor, host]);

  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      onSend();
      return;
    }
    if (pictureKey(editor, event) || formatKey(editor, event, () => setLinking(true)) || listTab(editor, event)) event.preventDefault();
  };

  const renderElement = useCallback((props: RenderElementProps) => <RichElementView {...props} />, []);
  const renderLeaf = useCallback((props: RenderLeafProps) => <RichLeafView {...props} />, []);

  return (
    <Slate
      editor={editor}
      initialValue={initial}
      onChange={(nodes) => {
        if (!editor.operations.some((op) => op.type !== 'set_selection')) return;
        const body = bodyOf(nodes.filter(isBlock));
        onChange(body.text, body.html);
      }}
    >
      <PictureContext.Provider value={host}>
        <ComposeToolbar linking={linking} onLinking={setLinking} savedReplies={savedReplies} />
      </PictureContext.Provider>
      <PictureContext.Provider value={host}>
      <Editable
        aria-label={label}
        aria-multiline="true"
        placeholder={placeholder}
        onKeyDown={onKeyDown}
        onClick={(event) => {
          // A press on the signature's picture keeps the cursor in the text above it (the picture is not a target to type at).
          if (!(event.target instanceof Node)) return;
          try {
            const node = ReactEditor.toSlateNode(editor, event.target);
            if (isPicture(node) && leaveSignaturePicture(editor, ReactEditor.findPath(editor, node))) {
              event.preventDefault();
              ReactEditor.focus(editor);
            }
          } catch {
            // A press outside Slate's own nodes (padding, a toolbar): the editor's default applies.
          }
        }}
        renderElement={renderElement}
        renderLeaf={renderLeaf}
        spellCheck
        className="min-h-[200px] shrink-0 max-w-[64ch] whitespace-pre-wrap py-4 [font-family:var(--font-reading)] text-[15.5px] leading-[27px] text-[var(--ink)] outline-none [&_li]:mb-1 [&_h3]:m-0 [&_h3]:mb-3 [&_p]:m-0 [&_p]:mb-3"
        data-testid="compose-body"
      />
      <KeyboardCatch />
      </PictureContext.Provider>
    </Slate>
  );
}));
