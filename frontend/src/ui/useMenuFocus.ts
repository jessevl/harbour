/**
 * @file useMenuFocus.ts
 * @description The keyboard of a menu button, as WAI-ARIA's menu button pattern has it, for Harbour's small menus that draw their own `role="menu"`: opening puts the focus on the first item (ArrowUp on the button: the last), ArrowDown and ArrowUp move through the items (wrapping), Home and End go to the ends, Escape closes the menu and gives the focus back to its button, and so does choosing an item. A choice that swaps an item for fields (Pick a time…) keeps the focus in the menu, on the first field. Escape is left alone while a date or time picker floats over the menu (it closes the picker first), and the Escape the menu takes is marked handled, so a window around it (the compose window) does not take it too.
 * Used by: the mail bar's menus (Dropdown: Reply options, More, the selection's menus; MoveMenu; SnoozeMenu) and Send later (SendButton).
 */
import { useEffect, useLayoutEffect, useRef, type RefObject } from 'react';

/** The items the arrows move through: the menu's items, and a checkbox in it ("Always for this sender"). */
const ITEMS = ['[role="menuitem"]', '[role="menuitemradio"]', '[role="menuitemcheckbox"]', 'input[type="checkbox"]'].map((s) => `${s}:not([disabled])`).join(',');
/** What may take the focus when an item was swapped for fields. */
const FOCUSABLE = 'input:not([disabled]),button:not([disabled]),[tabindex]:not([tabindex="-1"])';

export function menuItems(menu: HTMLElement): HTMLElement[] {
  return [...menu.querySelectorAll<HTMLElement>(ITEMS)];
}

const pickerOpen = (): boolean => document.querySelector('[data-floating-panel]') !== null;

export interface MenuFocus {
  open: boolean;
  /** Opens the menu (ArrowDown or ArrowUp on its button). */
  onOpen: () => void;
  /** Closes the menu (Escape). */
  onClose: () => void;
  /** Holds the button (the element with `aria-haspopup="menu"`), and the menu unless `menu` is given. */
  box: RefObject<HTMLElement | null>;
  /** The menu, when it is drawn elsewhere (a portal). */
  menu?: RefObject<HTMLElement | null>;
}

export function useMenuFocus({ open, onOpen, onClose, box, menu }: MenuFocus): void {
  const fromEnd = useRef(false);
  const calls = useRef({ onOpen, onClose });
  useLayoutEffect(() => {
    calls.current = { onOpen, onClose };
  });

  const button = (): HTMLElement | null => box.current?.querySelector<HTMLElement>('[aria-haspopup="menu"]') ?? null;
  const menuEl = (): HTMLElement | null => menu?.current ?? box.current?.querySelector<HTMLElement>('[role="menu"]') ?? null;

  // ArrowDown or ArrowUp on the button opens the menu (Enter and Space press the button, which opens it too).
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
      if (!(event.target instanceof Element) || event.target !== button()) return;
      event.preventDefault();
      fromEnd.current = event.key === 'ArrowUp';
      const list = menuEl();
      if (list) {
        const items = menuItems(list);
        (fromEnd.current ? items[items.length - 1] : items[0])?.focus();
      } else calls.current.onOpen();
    };
    el.addEventListener('keydown', onKey);
    return () => el.removeEventListener('keydown', onKey);
  });

  useLayoutEffect(() => {
    if (!open) return;
    const list = menuEl();
    const trigger = button();
    if (!list) return;
    const items = menuItems(list);
    (fromEnd.current ? items[items.length - 1] : items[0])?.focus();
    fromEnd.current = false;
    let inside = list.contains(document.activeElement);

    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        if (pickerOpen()) return;
        event.preventDefault();
        calls.current.onClose();
        trigger?.focus();
        return;
      }
      const all = menuItems(list);
      const at = event.target instanceof HTMLElement ? all.indexOf(event.target) : -1;
      if (at < 0 || all.length === 0) return;
      const to = event.key === 'ArrowDown' ? (at + 1) % all.length : event.key === 'ArrowUp' ? (at - 1 + all.length) % all.length : event.key === 'Home' ? 0 : event.key === 'End' ? all.length - 1 : -1;
      if (to < 0) return;
      event.preventDefault();
      all[to]?.focus();
    };
    const onIn = () => {
      inside = true;
    };
    const onOut = (event: FocusEvent) => {
      // Focus that goes somewhere else on purpose is let go; focus that is lost (its element left the menu) is not.
      if (event.relatedTarget instanceof Node && !list.contains(event.relatedTarget)) inside = false;
    };
    // An item swapped for fields took the focus with it: it goes to the first field instead of the page.
    const swapped = new MutationObserver((records) => {
      const active = document.activeElement;
      if (!inside || (active !== null && active !== document.body)) return;
      const added = records.flatMap((r) => [...r.addedNodes]).filter((n): n is HTMLElement => n instanceof HTMLElement);
      const field = added.map((n) => (n.matches(FOCUSABLE) ? n : n.querySelector<HTMLElement>(FOCUSABLE))).find((n) => n !== null);
      (field ?? menuItems(list)[0])?.focus();
    });
    list.addEventListener('keydown', onKey);
    list.addEventListener('focusin', onIn);
    list.addEventListener('focusout', onOut);
    swapped.observe(list, { childList: true, subtree: true });
    return () => {
      list.removeEventListener('keydown', onKey);
      list.removeEventListener('focusin', onIn);
      list.removeEventListener('focusout', onOut);
      swapped.disconnect();
      // Closed by a choice (or Escape) while the focus was in the menu: it goes back to the button.
      const active = document.activeElement;
      if (inside && (active === null || active === document.body || list.contains(active)) && trigger?.isConnected) trigger.focus();
    };
    // The menu is read again each time it opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);
}
