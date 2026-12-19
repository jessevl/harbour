/**
 * @file useMenuAt.ts
 * @description Where a bar menu is drawn: on the body (fixed, under its button, right-aligned), because the bar's tool strip scrolls and clips whatever is drawn inside it (the Snooze menu showed one item). Returns the ref for the menu and its style; `menuPortal` draws it.
 * Used by: SnoozeMenu, MoveMenu and RemindMenu (Dropdown in MailBar does the same for its own menus).
 */
import { useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode, type RefObject } from 'react';
import { createPortal } from 'react-dom';
import { menuPlace } from './menuPlace';

export function useMenuAt(open: boolean, box: RefObject<HTMLElement | null>): { menu: RefObject<HTMLDivElement | null>; at: CSSProperties } {
  const menu = useRef<HTMLDivElement>(null);
  const [at, setAt] = useState<CSSProperties>({});
  useLayoutEffect(() => {
    const rect = box.current?.getBoundingClientRect();
    // The place is read from the button once the menu opens (a layout read, so it is set before paint).
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (open && rect) setAt(menuPlace(rect, false, { width: window.innerWidth, height: window.innerHeight }));
  }, [open, box]);
  return { menu, at };
}

/** The menu's content on the body. */
export function menuPortal(content: ReactNode): ReactNode {
  return createPortal(content, document.body);
}

