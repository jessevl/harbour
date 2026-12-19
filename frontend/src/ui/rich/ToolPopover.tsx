/**
 * @file ToolPopover.tsx
 * @description A toolbar button that opens a small panel under it (or above it when the toolbar sits low, as it does docked over a phone's keyboard): the colour menu and the size and alignment menu. It acts on mouse-down like the other tools so the editor keeps its selection; Enter and Space open it from the keyboard, Escape (the cursor goes back to the text), a press outside and typing in the text close it, and the panel's buttons are in the tab order right after it. The panel is `fixed`, so the toolbar's own sideways scrolling does not clip it.
 * Used by: ColourMenu, SizeAlignMenu.
 */
import { useEffect, useLayoutEffect, useRef, useState, type ComponentProps, type CSSProperties, type ReactNode } from 'react';
import { ChromeIcon } from '@frameer/components';

const BUTTON = 'flex h-8 w-8 shrink-0 items-center justify-center rounded-[var(--radius-list)] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] aria-expanded:bg-[var(--paper-2)] aria-expanded:text-[var(--ink)] max-md:h-11 max-md:min-w-11';
const PANEL = 'fixed z-[70] w-max max-w-[calc(100vw-16px)] rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-2 shadow-[var(--shadow-pill)]';

interface Props {
  label: string;
  icon: ComponentProps<typeof ChromeIcon>['name'];
  /** The panel's contents; `close` shuts it (after a pick) and gives the focus back to the text. */
  children: (close: () => void) => ReactNode;
  /** Called as the panel opens, so a menu can keep the selection it will act on. */
  onOpen?: () => void;
  /** Called when the panel closes after a pick, to put the cursor back in the text. */
  onDone?: () => void;
}

export function ToolPopover({ label, icon, children, onOpen, onDone }: Props) {
  const [open, setOpen] = useState(false);
  const [at, setAt] = useState<CSSProperties>({});
  const box = useRef<HTMLSpanElement>(null);

  const toggle = () => {
    if (!open) onOpen?.();
    setOpen(!open);
  };
  const close = () => {
    setOpen(false);
    onDone?.();
  };

  useLayoutEffect(() => {
    const rect = box.current?.getBoundingClientRect();
    if (!open || !rect) return;
    const low = rect.top > window.innerHeight / 2;
    const left = Math.max(8, Math.min(rect.left, window.innerWidth - 300));
    setAt(low ? { left, bottom: window.innerHeight - rect.top + 4 } : { left, top: rect.bottom + 4 });
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const away = (event: PointerEvent) => {
      if (event.target instanceof Node && !box.current?.contains(event.target)) setOpen(false);
    };
    const key = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOpen(false);
        onDone?.();
      } else if (!['Shift', 'Control', 'Alt', 'Meta'].includes(event.key) && !(event.target instanceof Node && box.current?.contains(event.target))) {
        // Typing, or a style key, in the text: the panel has done its part and gets out of the way (the cursor is already in the text).
        setOpen(false);
      }
    };
    document.addEventListener('pointerdown', away);
    document.addEventListener('keydown', key);
    return () => {
      document.removeEventListener('pointerdown', away);
      document.removeEventListener('keydown', key);
    };
  }, [open, onDone]);

  return (
    <span ref={box} className="inline-flex">
      <button
        type="button"
        aria-label={label}
        title={label}
        aria-haspopup="dialog"
        aria-expanded={open}
        onMouseDown={(event) => {
          event.preventDefault();
          toggle();
        }}
        onKeyDown={(event) => {
          if (event.key !== 'Enter' && event.key !== ' ') return;
          event.preventDefault();
          toggle();
        }}
        className={BUTTON}
      >
        <ChromeIcon name={icon} size={18} aria-hidden="true" />
      </button>
      {open ? (
        <div role="dialog" aria-label={label} className={PANEL} style={at} onMouseDown={(event) => event.preventDefault()}>
          {children(close)}
        </div>
      ) : null}
    </span>
  );
}
