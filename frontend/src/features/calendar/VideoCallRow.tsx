/**
 * @file VideoCallRow.tsx
 * @description The event panel's Call row: with a call it shows **Join** and, for a link the person added (the event's own CONFERENCE property), Remove link; without one it offers **Add video call** with two choices, **Jitsi** (a new room on meet.jit.si with a random name, no account needed) and **Paste a link** (Zoom, Teams, Meet or Whereby). A link is only kept when it is on a service Join knows, so a call never ends up that cannot be joined. Read-only viewers see Join only.
 * Used by: the event panel and the new-event panel.
 */
import { useState } from 'react';
import { PropertyRow } from '@frameer/components/ui/PropertyRow';
import { LineIcon } from '@frameer/icons/LineIcon';
import { newJitsiLink, pastedCall, type VideoLink } from '@/lib/videoLink';
import { FIELD } from '@/ui/fields';
import { JoinButton } from '@/ui/VideoJoin';

interface Props {
  /** The call the event has now, from any of its places. */
  link: VideoLink | null;
  /** The link a person added (the draft's conference); only this one can be removed here. */
  added: string;
  writable: boolean;
  onChange: (conference: string) => void;
  /** Starts at the choice of Jitsi or a pasted link (the card's "Add video call" line is the press that opens it). */
  startOpen?: boolean;
}

const PILL = 'inline-flex h-8 items-center gap-1.5 rounded-full border border-[var(--line-2)] px-3 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11';

export function VideoCallRow({ link, added, writable, onChange, startOpen = false }: Props) {
  const [step, setStep] = useState<'closed' | 'choose' | 'paste'>(startOpen ? 'choose' : 'closed');
  const [text, setText] = useState('');
  const [problem, setProblem] = useState('');
  if (!link && !writable) return null;
  const paste = () => {
    const call = pastedCall(text);
    if (!call) {
      setProblem('Paste a Zoom, Teams, Meet, Whereby or Jitsi link.');
      return;
    }
    onChange(call.url);
    setStep('closed');
    setText('');
    setProblem('');
  };
  return (
    <PropertyRow line="videocall" tone="grey" label="Call" className="items-start">
      <div className="flex min-w-0 flex-col gap-1.5" data-testid="call-row">
        {link ? (
          <div className="flex flex-wrap items-center gap-1.5">
            <JoinButton link={link} />
            {writable && added !== '' ? (
              <button type="button" onClick={() => onChange('')} className={PILL}>
                Remove link
              </button>
            ) : null}
          </div>
        ) : step === 'closed' ? (
          <button type="button" onClick={() => setStep('choose')} className={`${PILL} w-fit`}>
            <LineIcon name="plus" size={14} inherit />
            Add video call
          </button>
        ) : step === 'choose' ? (
          <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label="Add video call">
            <button type="button" onClick={() => { onChange(newJitsiLink()); setStep('closed'); }} className={PILL}>
              <LineIcon name="videocall" size={14} inherit />
              Jitsi
              <span className="text-[12px] text-[var(--ink-2)]">no account</span>
            </button>
            <button type="button" onClick={() => setStep('paste')} className={PILL}>
              <LineIcon name="copylink" size={14} inherit />
              Paste a link
            </button>
            <button type="button" onClick={() => setStep('closed')} className="h-8 rounded-full px-2 text-[13px] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] max-md:h-11">
              Cancel
            </button>
          </div>
        ) : (
          <div className="flex min-w-0 flex-col gap-1">
            <div className="flex min-w-0 items-center gap-1.5">
              <input
                autoFocus
                value={text}
                onChange={(event) => {
                  setText(event.target.value);
                  setProblem('');
                }}
                onKeyDown={(event) => {
                  if (event.key === 'Enter') {
                    event.preventDefault();
                    event.stopPropagation();
                    paste();
                  }
                }}
                aria-label="Video call link"
                placeholder="https://…"
                className={`${FIELD} min-w-0 flex-1`}
              />
              <button type="button" onClick={paste} className={PILL}>
                Add
              </button>
            </div>
            {problem ? (
              <span role="alert" className="text-[12.5px] text-[var(--ink-2)]">
                {problem}
              </span>
            ) : null}
          </div>
        )}
      </div>
    </PropertyRow>
  );
}
