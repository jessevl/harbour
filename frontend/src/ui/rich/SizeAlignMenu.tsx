/**
 * @file SizeAlignMenu.tsx
 * @description "Text size and alignment" in the compose toolbar: one popover with Small, Normal and Large text, and Align left, Align centre and Align right for the selected lines. What is on at the cursor shows pressed; choosing one acts at once and puts the cursor back in the text.
 * Used by: ComposeToolbar.
 */
import { ReactEditor, useSlateStatic } from 'slate-react';
import { ChromeIcon } from '@frameer/components';
import type { Align, TextSize } from '@/lib/richText';
import { ToolPopover } from './ToolPopover';
import { syncSelection } from './richEditor';
import { setAlign, setSize } from './richFormat';

const OPTION = 'flex h-9 min-w-9 items-center justify-center gap-1.5 rounded-[var(--radius-list)] px-2.5 text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] aria-pressed:bg-[var(--paper-2)] aria-pressed:text-[var(--ink)] aria-pressed:shadow-[inset_0_0_0_1px_var(--line-2)] max-md:h-11 max-md:min-w-11';

const SIZES: Array<{ size: TextSize; label: string; fontSize: string }> = [
  { size: 'small', label: 'Small', fontSize: '12px' },
  { size: '', label: 'Normal', fontSize: '15px' },
  { size: 'large', label: 'Large', fontSize: '20px' },
];

const ALIGNS: Array<{ align: Align; label: string; icon: 'alignLeft' | 'alignCenter' | 'alignRight' }> = [
  { align: '', label: 'Align left', icon: 'alignLeft' },
  { align: 'center', label: 'Align centre', icon: 'alignCenter' },
  { align: 'right', label: 'Align right', icon: 'alignRight' },
];

export function SizeAlignMenu({ size, align }: { size: TextSize; align: Align }) {
  const editor = useSlateStatic();
  const back = () => setTimeout(() => ReactEditor.focus(editor), 0);
  return (
    <ToolPopover label="Text size and alignment" icon="textFormat" onOpen={() => syncSelection(editor)} onDone={back}>
      {(close) => (
        <div className="flex flex-col gap-1">
          <div role="group" aria-label="Text size" className="flex gap-1">
            {SIZES.map((s) => (
              <button
                key={s.label}
                type="button"
                aria-pressed={size === s.size}
                onClick={() => {
                  setSize(editor, s.size);
                  close();
                }}
                className={OPTION}
              >
                <span aria-hidden="true" style={{ fontSize: s.fontSize, lineHeight: 1 }}>
                  A
                </span>
                <span className="text-[13px]">{s.label}</span>
              </button>
            ))}
          </div>
          <div role="group" aria-label="Alignment" className="flex gap-1">
            {ALIGNS.map((a) => (
              <button
                key={a.label}
                type="button"
                aria-label={a.label}
                title={a.label}
                aria-pressed={align === a.align}
                onClick={() => {
                  setAlign(editor, a.align);
                  close();
                }}
                className={OPTION}
              >
                <ChromeIcon name={a.icon} size={18} aria-hidden="true" />
              </button>
            ))}
          </div>
        </div>
      )}
    </ToolPopover>
  );
}
