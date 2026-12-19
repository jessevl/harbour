/**
 * @file MessageColours.tsx
 * @description "Show original colours" for a designed HTML mail in the dark theme: the server inverts such mail to the dark paper (darkmail.go) and reports `designed`; this hook holds whether the person asked for the sender's own colours instead (kept per sender on the device, mailPrefsStore) and the icon button for the message's header row. The button is only there when it would change something: the dark theme and a mail that is designed.
 * Used by: the single-mail reader and the open message of a conversation.
 */
import { useCallback, useState } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { useMailPrefs } from '@/stores/mailPrefsStore';
import { useDark } from './useDark';

export function useMessageColours(address: string) {
  const dark = useDark();
  const key = address.trim().toLowerCase();
  const original = useMailPrefs((s) => key !== '' && s.originalColours.includes(key));
  const [designed, setDesigned] = useState(false);
  const toggle = useCallback(() => useMailPrefs.getState().setOriginalColours(key, !original), [key, original]);
  const button = dark && designed ? (
    <button
      type="button"
      aria-label={original ? 'Adapt colours to the dark theme' : 'Show original colours'}
      title={original ? 'Adapt colours to the dark theme' : 'Show original colours'}
      aria-pressed={original}
      onClick={toggle}
      data-testid="original-colours"
      className="flex h-8 w-8 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] aria-pressed:bg-[var(--paper-3)] aria-pressed:text-[var(--ink)] max-sm:h-11 max-sm:w-11"
    >
      <LineIcon name="sun" size={16} inherit />
    </button>
  ) : null;
  return { original, onDesigned: setDesigned, button };
}
