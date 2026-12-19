/**
 * @file ConnectShell.tsx
 * @description The frame of a provider's card on Connect: the provider's mark, its name and who it is for, a tag with the way in ("Code on any device", "Browser sign-in", "App password"), then the steps and the admin's note at the foot. The cards share it so the three look alike.
 * Used by: MicrosoftConnect, GoogleConnect and PasswordConnect.
 */
import type { ReactNode } from 'react';
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';

export function ConnectShell({ id, icon, name, sub, way, children, note }: { id: string; icon: LineName; name: string; sub: string; way: string; children: ReactNode; note?: { title: string; text: string } }) {
  return (
    <section aria-labelledby={`${id}-title`} data-testid={`connect-${id}`} className="flex flex-col gap-3.5 rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--paper)] p-4">
      <div className="flex items-center gap-3">
        <span aria-hidden="true" className="flex h-10 w-10 flex-none items-center justify-center rounded-[13px] bg-[var(--paper-3)]">
          <LineIcon name={icon} size={22} />
        </span>
        <div className="min-w-0 flex-1">
          <h3 id={`${id}-title`} className="text-[17px] font-[650] leading-tight">{name}</h3>
          <p className="text-[12.5px] text-[var(--ink-2)]">{sub}</p>
        </div>
        <span className="flex-none rounded-full bg-[var(--paper-3)] px-2.5 py-0.5 text-xs font-medium text-[var(--ink-2)]">{way}</span>
      </div>
      <div className="flex flex-col gap-3.5">{children}</div>
      {note ? (
        <div className="mt-1 flex gap-2.5 rounded-[var(--radius-list)] bg-[var(--paper-2)] px-3.5 py-3 text-[12.5px] leading-[1.45] text-[var(--ink-2)]">
          <LineIcon name="server" size={18} />
          <span>
            <b className="block text-[13px] font-semibold text-[var(--ink)]">{note.title}</b>
            {note.text}
          </span>
        </div>
      ) : null}
    </section>
  );
}

/** A numbered step of a card. */
export function Step({ n, children }: { n: number; children: ReactNode }) {
  return (
    <p className="flex gap-2.5 text-[13.5px] leading-[1.5] text-[var(--ink-2)]">
      <span aria-hidden="true" className="flex h-[22px] w-[22px] flex-none items-center justify-center rounded-full bg-[var(--ink)] text-xs font-semibold text-[var(--paper)]">{n}</span>
      <span>{children}</span>
    </p>
  );
}
