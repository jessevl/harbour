/**
 * @file ComposeToolbar.tsx
 * @description The formatting toolbar above a mail's body, in groups with thin dividers: Undo and Redo | Bold, Italic, Underline, Strikethrough | Heading | Bulleted list, Numbered list, Indent less, Indent more | Quote, Link | Clear formatting | Insert a saved reply (a mail only; SavedRepliesMenu). Each has a tooltip with its shortcut; the formats show whether they are on where the cursor is (aria-pressed), and the buttons that cannot act now are disabled (Undo with nothing to undo, Indent outside a list). It also holds the link form (the address, Add link, Remove link) that Link and Cmd or Ctrl+K open. On a phone with the keyboard up it is docked just above the keyboard. Buttons keep the editor's selection (they act on mouse-down and never take focus from the text); a row narrower than 600 px has no dividers and is one row: on a desktop (the compose window, the inline reply) with room for it (360 px or more) it shows Bold, Italic, Underline, text colour, size and alignment, bulleted list, quote, link and saved replies, and the rest (undo, redo, strikethrough, heading, numbered list, indent, line, picture, clear) behind "More formatting"; on a phone, or narrower than that, at most five tools (Bold, Italic, bulleted list, link and saved replies, the colour in place of the saved replies when there are none) and the rest, colour, size and alignment included, behind "More formatting". A colour or size picked in a menu inside More formatting acts before More closes, and More closes in the same click, after the pick is applied. Wider rows show everything in groups with dividers and scroll sideways if they must (a ResizeObserver decides).
 * Used by: ComposeEditor, inside its Slate context.
 */
import { memo, useEffect, useRef, useState, type ComponentProps, type FormEvent, type ReactNode } from 'react';
import { Transforms, type BaseSelection, type Editor } from 'slate';
import { ReactEditor, useSlate, useSlateSelector, useSlateStatic } from 'slate-react';
import { ChromeIcon } from '@frameer/components';
import { useKeyboardInset } from '@/lib/keyboardInset';
import type { Align, TextSize } from '@/lib/richText';
import { usePictureHost } from '@/ui/rich/pictureContext';
import { ColourMenu } from '@/ui/rich/ColourMenu';
import { ToolPopover } from '@/ui/rich/ToolPopover';
import { SavedRepliesMenu } from './SavedRepliesMenu';
import { SizeAlignMenu } from '@/ui/rich/SizeAlignMenu';
import { activeAlign, activeColour, activeSize } from '@/ui/rich/richFormat';
import { insertRule } from '@/ui/rich/richPicture';
import { activeLink, canIndent, canRedo, canUndo, clearFormatting, indentItems, isBlockActive, isMarkActive, liveSelection, redo, removeLink, setLink, syncSelection, toggleHeading, toggleList, toggleMark, toggleQuote, undo } from '@/ui/rich/richEditor';

const BUTTON = 'flex h-8 w-8 max-md:h-11 max-md:w-11 shrink-0 items-center justify-center rounded-[var(--radius-list)] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] aria-pressed:bg-[var(--paper-2)] aria-pressed:text-[var(--ink)] aria-pressed:shadow-[inset_0_0_0_1px_var(--line-2)] disabled:pointer-events-none disabled:opacity-40 max-md:h-11 max-md:min-w-11';
/** The toolbar's width (px) under which the rarer buttons move behind "More formatting". */
const NARROW_BELOW = 600;
/** Under this width (px) even a desktop's toolbar keeps only the short phone row; between this and NARROW_BELOW it shows the common tools directly. */
const SHORT_BELOW = 360;
/** The width (CSS px) from which a window counts as a desktop: where the buttons are 32 px and there is room for colour, size and underline in the row. */
const DESKTOP_QUERY = '(min-width: 768px)';
const MOD = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘' : 'Ctrl+';

/** What the buttons show: which formats are on where the cursor is, and which actions can act now. */
interface ToolState {
  undo: boolean;
  redo: boolean;
  bold: boolean;
  italic: boolean;
  underline: boolean;
  strike: boolean;
  heading: boolean;
  bullets: boolean;
  numbers: boolean;
  outdent: boolean;
  indent: boolean;
  quote: boolean;
  link: boolean;
  color: string;
  bg: string;
  size: TextSize;
  align: Align;
}

function toolState(editor: Editor): ToolState {
  return {
    undo: canUndo(editor),
    redo: canRedo(editor),
    bold: isMarkActive(editor, 'bold'),
    italic: isMarkActive(editor, 'italic'),
    underline: isMarkActive(editor, 'underline'),
    strike: isMarkActive(editor, 'strike'),
    heading: isBlockActive(editor, 'heading'),
    bullets: isBlockActive(editor, 'bulleted-list'),
    numbers: isBlockActive(editor, 'numbered-list'),
    outdent: canIndent(editor, -1),
    indent: canIndent(editor, 1),
    quote: isBlockActive(editor, 'quote'),
    link: activeLink(editor) !== null,
    color: activeColour(editor, 'color'),
    bg: activeColour(editor, 'bg'),
    size: activeSize(editor),
    align: activeAlign(editor),
  };
}

const sameState = (a: ToolState | null, b: ToolState): boolean => a !== null && (Object.keys(b) as (keyof ToolState)[]).every((key) => a[key] === b[key]);

/** The toolbar reads the cursor's formats, but it is drawn again only when one of them changes, not on every key (the formats of the text being typed are the same key after key); a memoised icon with the same name is skipped each time. */
const Icon = memo(function Icon({ name }: { name: ComponentProps<typeof ChromeIcon>['name'] }) {
  return <ChromeIcon name={name} size={18} aria-hidden="true" />;
});

/** A toolbar button. `on` is given for the formats that are on or off (aria-pressed), left out for the actions; `shortcut` is what the tooltip shows after the name. */
function Tool({ label, shortcut, on, disabled = false, onPress, children }: { label: string; shortcut?: string; on?: boolean; disabled?: boolean; onPress: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-label={label}
      aria-pressed={on}
      disabled={disabled}
      title={shortcut ? `${label} (${shortcut})` : label}
      onMouseDown={(event) => {
        event.preventDefault();
        onPress();
      }}
      onKeyDown={(event) => {
        if (event.key !== 'Enter' && event.key !== ' ') return;
        event.preventDefault();
        onPress();
      }}
      className={BUTTON}
    >
      {children}
    </button>
  );
}

const Divider = () => <span aria-hidden="true" className="mx-1.5 @max-[580px]/tb:mx-0.5 h-5 w-px shrink-0 bg-[var(--line-2)]" />;

interface Props {
  /** The link form is open (from the toolbar or Cmd or Ctrl+K). */
  linking: boolean;
  onLinking: (open: boolean) => void;
  /** Offers "Insert a saved reply" (a mail; not the editor of a saved reply itself). */
  savedReplies?: boolean;
}

/** The link form: the address for the selection, Add link, and Remove link when the cursor is in one. */
function LinkForm({ onClose }: { onClose: () => void }) {
  const editor = useSlate();
  const current = activeLink(editor);
  const [value, setValue] = useState(current?.url.replace(/^mailto:/, '') ?? '');
  const [error, setError] = useState('');
  const saved = useRef<BaseSelection>(liveSelection(editor));
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => input.current?.focus(), []);

  const back = () => {
    if (saved.current) Transforms.select(editor, saved.current);
    onClose();
    // Back to the text once the form has gone, so its leaving does not take the focus with it.
    setTimeout(() => ReactEditor.focus(editor), 0);
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (saved.current) Transforms.select(editor, saved.current);
    if (!setLink(editor, value)) {
      setError('That is not a web or mail address.');
      return;
    }
    saved.current = editor.selection;
    back();
  };
  return (
    <form onSubmit={submit} className="flex flex-wrap items-center gap-2 py-1.5" data-testid="link-form">
      <label htmlFor="compose-link" className="text-[13px] text-[var(--ink-2)]">
        Link to
      </label>
      <input
        ref={input}
        id="compose-link"
        value={value}
        placeholder="example.org or name@example.org"
        aria-invalid={error !== ''}
        aria-describedby={error ? 'compose-link-error' : undefined}
        onChange={(event) => {
          setValue(event.target.value);
          setError('');
        }}
        onKeyDown={(event) => {
          if (event.key === 'Escape') {
            event.preventDefault();
            back();
          }
        }}
        className="h-8 min-w-[220px] flex-1 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] px-2.5 text-[13.5px] text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
      />
      <button type="submit" className="h-8 rounded-full bg-[var(--coral-strong)] px-3.5 text-[13px] font-semibold text-white outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
        {current ? 'Change link' : 'Add link'}
      </button>
      {current ? (
        <button
          type="button"
          onClick={() => {
            if (saved.current) Transforms.select(editor, saved.current);
            removeLink(editor);
            saved.current = editor.selection;
            back();
          }}
          className="h-8 rounded-full border border-[var(--line-2)] px-3 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
        >
          Remove link
        </button>
      ) : null}
      <button type="button" onClick={back} className="h-8 rounded-full px-3 text-[13px] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
        Cancel
      </button>
      {error ? (
        <p id="compose-link-error" role="alert" className="w-full text-[12.5px] text-[var(--ink)]">
          {error}
        </p>
      ) : null}
    </form>
  );
}

export function ComposeToolbar({ linking, onLinking, savedReplies = false }: Props) {
  const editor = useSlateStatic();
  const pictures = usePictureHost();
  const picker = useRef<HTMLInputElement>(null);
  const on = useSlateSelector(toolState, sameState);
  // On a phone with the keyboard up the toolbar is fixed just above it (visualViewport), so the keys never cover it; its place in the page stays reserved.
  const inset = useKeyboardInset();
  const focused = useSlateSelector((e) => ReactEditor.isFocused(e));
  const docked = inset > 0 && focused;
  // Narrower than every button needs, the rarer ones (strikethrough, heading, indent, line, clear) go behind "More formatting" instead of being cut off at the edge.
  const bar = useRef<HTMLDivElement>(null);
  // full: everything in groups; medium (a desktop's compose window, the inline reply): the common tools in the row, including colour, size and alignment, the rest behind More; short (a phone, a very narrow row): five tools and More.
  const [mode, setMode] = useState<'full' | 'medium' | 'short'>('full');
  useEffect(() => {
    const el = bar.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const watch = () => {
      const width = el.clientWidth;
      if (width <= 0 || width >= NARROW_BELOW) setMode('full');
      else setMode(width >= SHORT_BELOW && typeof window.matchMedia === 'function' && window.matchMedia(DESKTOP_QUERY).matches ? 'medium' : 'short');
    };
    watch();
    const seen = new ResizeObserver(watch);
    seen.observe(el);
    return () => seen.disconnect();
  }, []);
  const narrow = mode !== 'full';
  const short = mode === 'short';
  const colourTool = <ColourMenu color={on.color} bg={on.bg} />;
  const sizeTool = <SizeAlignMenu size={on.size} align={on.align} />;
  const strike = (
    <Tool label="Strikethrough" shortcut={`${MOD}Shift+X`} on={on.strike} onPress={() => toggleMark(editor, 'strike')}>
      <Icon name="strikethrough" />
    </Tool>
  );
  const heading = (
    <Tool label="Heading" shortcut="type ## and a space" on={on.heading} onPress={() => toggleHeading(editor)}>
      <Icon name="heading" />
    </Tool>
  );
  const indents = (
    <>
      <Tool label="Indent less" shortcut={`Shift+Tab, ${MOD}[`} disabled={!on.outdent} onPress={() => indentItems(editor, -1)}>
        <Icon name="indentLess" />
      </Tool>
      <Tool label="Indent more" shortcut={`Tab, ${MOD}]`} disabled={!on.indent} onPress={() => indentItems(editor, 1)}>
        <Icon name="indentMore" />
      </Tool>
    </>
  );
  const rule = (
    <Tool
      label="Horizontal line"
      onPress={() => {
        syncSelection(editor);
        insertRule(editor);
      }}
    >
      <Icon name="minus" />
    </Tool>
  );
  const clear = (
    <Tool label="Clear formatting" shortcut={`${MOD}\\`} onPress={() => clearFormatting(editor)}>
      <Icon name="clearFormatting" />
    </Tool>
  );
  const undoTool = (
    <Tool label="Undo" shortcut={`${MOD}Z`} disabled={!on.undo} onPress={() => undo(editor)}>
      <Icon name="undo" />
    </Tool>
  );
  const redoTool = (
    <Tool label="Redo" shortcut={`${MOD}Shift+Z`} disabled={!on.redo} onPress={() => redo(editor)}>
      <Icon name="redo" />
    </Tool>
  );
  const boldTool = (
    <Tool label="Bold" shortcut={`${MOD}B`} on={on.bold} onPress={() => toggleMark(editor, 'bold')}>
      <Icon name="bold" />
    </Tool>
  );
  const italicTool = (
    <Tool label="Italic" shortcut={`${MOD}I`} on={on.italic} onPress={() => toggleMark(editor, 'italic')}>
      <Icon name="italic" />
    </Tool>
  );
  const underlineTool = (
    <Tool label="Underline" shortcut={`${MOD}U`} on={on.underline} onPress={() => toggleMark(editor, 'underline')}>
      <Icon name="underline" />
    </Tool>
  );
  const bulletTool = (
    <Tool label="Bulleted list" shortcut={`${MOD}Shift+8`} on={on.bullets} onPress={() => toggleList(editor, 'bulleted-list')}>
      <Icon name="listView" />
    </Tool>
  );
  const numberTool = (
    <Tool label="Numbered list" shortcut={`${MOD}Shift+7`} on={on.numbers} onPress={() => toggleList(editor, 'numbered-list')}>
      <Icon name="numberedList" />
    </Tool>
  );
  const quoteTool = (
    <Tool label="Quote" shortcut={`${MOD}Shift+9`} on={on.quote} onPress={() => toggleQuote(editor)}>
      <Icon name="quote" />
    </Tool>
  );
  const linkTool = (
    <Tool label="Link" shortcut={`${MOD}K`} on={on.link} onPress={() => onLinking(!linking)}>
      <Icon name="link" />
    </Tool>
  );
  const pictureTool = pictures ? (
    <Tool
      label="Insert picture"
      onPress={() => {
        syncSelection(editor);
        picker.current?.click();
      }}
    >
      <Icon name="image" />
    </Tool>
  ) : null;
  return (
    <div className="@container/tb sticky top-0 z-[1] border-b border-[var(--line)] bg-[var(--paper)]" style={docked ? { minHeight: 45 } : undefined}>
      <div
        data-testid="compose-toolbar-dock"
        data-docked={docked ? 'true' : 'false'}
        className={docked ? 'fixed inset-x-0 z-[60] border-t border-[var(--line)] bg-[var(--paper)] px-2' : ''}
        style={docked ? { bottom: inset } : undefined}
      >
      <div ref={bar} role="toolbar" aria-label="Formatting" aria-orientation="horizontal" data-narrow={narrow ? 'true' : 'false'} data-mode={mode} className={`flex items-center gap-0.5 py-1.5 @max-[580px]/tb:gap-0 ${narrow ? '' : 'overflow-x-auto'}`} data-testid="compose-toolbar">
        {narrow ? null : (
          <>
            {undoTool}
            {redoTool}
            <Divider />
          </>
        )}
        {boldTool}
        {italicTool}
        {short ? null : underlineTool}
        {narrow ? null : strike}
        {narrow ? null : <Divider />}
        {/* Narrow: five tools in the row (Bold, Italic, list, link, saved replies, or the colour when a mail has none) and the rest behind More. */}
        {short && savedReplies ? null : colourTool}
        {short ? null : sizeTool}
        {narrow ? null : (
          <>
            <Divider />
            {heading}
            <Divider />
          </>
        )}
        {bulletTool}
        {narrow ? null : numberTool}
        {narrow ? null : indents}
        {narrow ? null : <Divider />}
        {short ? null : quoteTool}
        {linkTool}
        {narrow ? null : rule}
        {narrow ? null : <Divider />}
        {narrow ? null : pictureTool}
        <input
          ref={picker}
          type="file"
          accept="image/*"
          multiple
          data-testid="picture-input"
          aria-label="Choose pictures"
          tabIndex={-1}
          className="sr-only"
          onChange={(event) => {
            const chosen = [...(event.target.files ?? [])];
            event.target.value = '';
            if (chosen.length > 0) pictures?.insertFiles(chosen);
          }}
        />
        {narrow ? null : clear}
        {savedReplies ? (
          <>
            {narrow ? null : <Divider />}
            <SavedRepliesMenu className={BUTTON} />
          </>
        ) : null}
        {narrow ? (
          <ToolPopover label="More formatting" icon="more" onOpen={() => syncSelection(editor)} onDone={() => setTimeout(() => ReactEditor.focus(editor), 0)}>
            {(close) => (
              <div role="group" aria-label="More formatting" className="flex max-w-[260px] flex-wrap items-center gap-0.5" onClick={(event) => {
                  // In the bubble phase, after the pressed button's own handler has run (a colour or size picked in a menu inside this one must act first), and at once: closing a tick later left the panel open for a moment, where a press on its tools hit a panel that was going away.
                  if (event.target instanceof Element && event.target.closest('button') && !event.target.closest('[aria-haspopup]')) close();
                }}>
                {short && savedReplies ? colourTool : null}
                {short ? sizeTool : null}
                {undoTool}
                {redoTool}
                {short ? underlineTool : null}
                {strike}
                {heading}
                {numberTool}
                {short ? quoteTool : null}
                {indents}
                {rule}
                {pictureTool}
                {clear}
              </div>
            )}
          </ToolPopover>
        ) : null}
      </div>
      {linking ? <LinkForm onClose={() => onLinking(false)} /> : null}
      </div>
    </div>
  );
}
