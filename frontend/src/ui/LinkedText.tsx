/**
 * @file LinkedText.tsx
 * @description Text with web addresses made clickable (they open in a new tab with `noopener noreferrer`); line breaks and blank lines are kept as written. Only `http` and `https` addresses become links. The `reading` look is the plain-text mail's (Literata, 15.5 px); the `notes` look is the event panel's own text size.
 * Used by: the message body, the print view and the event panel (a read-only event's notes).
 */
import { splitLinks } from '@/lib/links';

const LOOKS = {
  reading: 'font-[family-name:var(--font-reading)] text-[15.5px] leading-[26px]',
  notes: 'text-sm leading-snug',
} as const;

interface Props {
  text: string;
  look?: keyof typeof LOOKS;
  testId?: string;
}

export function LinkedText({ text, look = 'reading', testId = 'message-text' }: Props) {
  return (
    <div className={`whitespace-pre-wrap break-words text-[var(--ink)] ${LOOKS[look]}`} data-testid={testId}>
      {splitLinks(text).map((part, i) =>
        i % 2 === 1 ? (
          <a key={i} href={part} target="_blank" rel="noopener noreferrer" className="underline decoration-[var(--line-2)] underline-offset-2 hover:decoration-current">
            {part}
          </a>
        ) : (
          part
        ),
      )}
    </div>
  );
}
