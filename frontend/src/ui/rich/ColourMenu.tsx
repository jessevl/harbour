/**
 * @file ColourMenu.tsx
 * @description "Text colour and highlight" in the compose toolbar: one popover with the eight text colours and "Automatic", then the eight highlights and "None" (lib/mailColors). A swatch shows with a check whether it is the colour at the cursor; choosing one colours the selection (or the next words typed) and puts the cursor back in the text.
 * Used by: ComposeToolbar.
 */
import { ReactEditor, useSlateStatic } from 'slate-react';
import { ChromeIcon } from '@frameer/components';
import { HIGHLIGHT_COLORS, TEXT_COLORS, type MailColor } from '@/lib/mailColors';
import { ToolPopover } from './ToolPopover';
import { syncSelection } from './richEditor';
import { setColour, type ColourKind } from './richFormat';

const SWATCH = 'flex h-7 w-7 items-center justify-center rounded-full border border-[var(--line-2)] outline-none hover:scale-110 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-9 max-md:w-9';
const AUTO = 'h-7 rounded-full border border-[var(--line-2)] px-3 text-[12.5px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] aria-pressed:bg-[var(--paper-2)] max-md:h-9';

function Row({ title, kind, colors, current, none, onPick }: { title: string; kind: ColourKind; colors: readonly MailColor[]; current: string; none: string; onPick: (kind: ColourKind, hex: string | null) => void }) {
  return (
    <div role="group" aria-label={title} className="flex flex-col gap-1.5 pb-2 last:pb-0">
      <p aria-hidden="true" className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">
        {title}
      </p>
      <div className="grid grid-cols-8 gap-1.5">
        {colors.map((c) => (
          <button key={c.hex} type="button" aria-label={`${title}: ${c.name}`} title={c.name} aria-pressed={current === c.hex} onClick={() => onPick(kind, c.hex)} className={SWATCH} style={{ backgroundColor: c.hex }}>
            {current === c.hex ? <ChromeIcon name="check" size={14} aria-hidden="true" className="text-white mix-blend-difference" /> : null}
          </button>
        ))}
      </div>
      <button type="button" aria-pressed={current === ''} onClick={() => onPick(kind, null)} className={`${AUTO} self-start`}>
        {none}
      </button>
    </div>
  );
}

export function ColourMenu({ color, bg }: { color: string; bg: string }) {
  const editor = useSlateStatic();
  const back = () => setTimeout(() => ReactEditor.focus(editor), 0);
  return (
    <ToolPopover label="Text colour and highlight" icon="highlighter" onOpen={() => syncSelection(editor)} onDone={back}>
      {(close) => {
        const pick = (kind: ColourKind, hex: string | null) => {
          setColour(editor, kind, hex);
          close();
        };
        return (
          <div className="w-[min(280px,calc(100vw-32px))]">
            <Row title="Text colour" kind="color" colors={TEXT_COLORS} current={color} none="Automatic" onPick={pick} />
            <Row title="Highlight" kind="bg" colors={HIGHLIGHT_COLORS} current={bg} none="No highlight" onPick={pick} />
          </div>
        );
      }}
    </ToolPopover>
  );
}
