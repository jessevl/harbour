/**
 * @file usePhoneBar.ts
 * @description Tells the phone's chrome (styles/phone-chrome.css) that a screen has its own bottom bar: `thread` (the thread's action bar replaces the tab bar) or `compose` (the page's Send row has the screen). It is an attribute on the body that the CSS reads, set before paint and removed with the screen: a `body:has(...)` rule makes the browser check the whole page on every change, which cost a phone about 70 ms of style work on each archive.
 * Used by: ThreadActionBar and the compose page.
 */
import { useLayoutEffect } from 'react';

export function usePhoneBar(mode: 'thread' | 'compose' | null): void {
  useLayoutEffect(() => {
    if (!mode) return;
    document.body.dataset.phoneBar = mode;
    return () => {
      delete document.body.dataset.phoneBar;
    };
  }, [mode]);
}
