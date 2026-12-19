/**
 * @file useDark.ts
 * @description Whether the page is in its dark theme right now (Frameer puts `dark` on the root element, from the preference or the system), so the reader asks the server for the paper and ink of the same theme for the mail's document.
 * Used by: the message body.
 */
import { useEffect, useState } from 'react';

const isDark = (): boolean => typeof document !== 'undefined' && document.documentElement.classList.contains('dark');

export function useDark(): boolean {
  const [dark, setDark] = useState(isDark);
  useEffect(() => {
    const observer = new MutationObserver(() => setDark(isDark()));
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] });
    return () => observer.disconnect();
  }, []);
  return dark;
}
