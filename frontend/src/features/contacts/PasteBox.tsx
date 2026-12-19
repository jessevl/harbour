/**
 * @file PasteBox.tsx
 * @description The paste box: "Paste a signature, a vCard or a message, or just type a name". The text sits in a real textarea; behind it the same text is drawn with each span the server recognised tinted by what it is (name, relation, number, e-mail address, address). The tints are hue tokens, never coral. The box says nothing is saved until the person creates the card.
 * Used by: the New contact page.
 */
import { useMemo } from 'react';
import type { ParseSpan, SpanField } from '@/api/contactsTypes';
import type { Hue } from '@/api/types';
import { hueVar } from '@/lib/hue';
import { segments } from './segments';

const TINT: Record<SpanField, Hue> = { name: 'green', relation: 'pink', phone: 'blue', email: 'blue', address: 'teal', knows: 'purple' };

const SHARED = 'whitespace-pre-wrap break-words px-3.5 py-3 text-[15px] leading-[1.55] [font-family:var(--font-reading)]';

export function PasteBox({ text, spans, onChange }: { text: string; spans: readonly ParseSpan[]; onChange: (text: string) => void }) {
  const parts = useMemo(() => segments(text, spans), [text, spans]);
  return (
    <div className="rounded-[var(--radius-list)] border border-[var(--coral-line)] bg-[var(--paper)] shadow-[0_0_0_3px_var(--coral-soft)]">
      <label htmlFor="paste-box" className="flex items-center gap-2 px-3.5 pt-2.5 text-[12.5px] text-[var(--ink-2)]">
        Paste a signature, a vCard or a message, or just type a name
      </label>
      <div className="relative min-h-[84px]">
        <div aria-hidden="true" className={`pointer-events-none absolute inset-0 text-transparent ${SHARED}`} data-testid="paste-highlights">
          {parts.map((part, index) =>
            part.field ? (
              <mark key={index} data-field={part.field} className="rounded-[5px] text-transparent" style={{ background: hueVar(TINT[part.field], 'fill'), boxShadow: `0 0 0 1px ${hueVar(TINT[part.field], 'stroke')}` }}>
                {part.text}
              </mark>
            ) : (
              <span key={index}>{part.text}</span>
            ),
          )}
          {text.endsWith('\n') ? '​' : null}
        </div>
        <textarea
          id="paste-box"
          value={text}
          onChange={(event) => onChange(event.target.value)}
          rows={3}
          spellCheck={false}
          className={`relative block min-h-[84px] w-full resize-y bg-transparent text-[var(--ink)] outline-none ${SHARED}`}
        />
      </div>
    </div>
  );
}
