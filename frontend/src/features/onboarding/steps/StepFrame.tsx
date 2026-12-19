/**
 * @file StepFrame.tsx
 * @description The card every onboarding step sits in: the Harbour mark, the five-segment progress bar and the step's name on top, the clay band where the harbour builds as the steps go, the step's own content, and the buttons at the bottom. 400 px wide on a desktop canvas (at least the seed's 760 px tall), the full screen on a phone. Also the small parts the steps share: the lead paragraph, the primary and ghost buttons, a one-of-many tile and a many-of-many row.
 * Used by: the onboarding steps.
 */
import type { ReactNode } from 'react';
import { Button, ChromeIcon } from '@frameer/components';
import { HarbourMark } from '@/brand/HarbourMark';
import { SectionPicture, type PictureSection } from '@/pictures';
import { STEP_LABEL, progressOf, type Step } from '../onboardingState';

interface FrameProps {
  step: Step;
  /** The name for assistive technology, and the heading. */
  title: string;
  /** Which of the band's pictures; defaults to the step's. */
  band?: PictureSection;
  children: ReactNode;
  footer?: ReactNode;
}

const BAND: Record<Step, PictureSection> = { welcome: 'build1', email: 'build2', calendar: 'build3', contacts: 'build4', 'sign-in': 'build5', done: 'build6' };

function Progress({ step }: { step: Step }) {
  const n = progressOf(step);
  return (
    <div className="flex flex-1 gap-1" role="progressbar" aria-label={`Step ${n} of 5`} aria-valuemin={1} aria-valuemax={5} aria-valuenow={n}>
      {[1, 2, 3, 4, 5].map((i) => (
        <span key={i} className={`h-1 flex-1 rounded-full ${i <= n ? 'bg-[var(--coral)]' : 'bg-[var(--paper-3)]'}`} />
      ))}
    </div>
  );
}

export function StepFrame({ step, title, band, children, footer }: FrameProps) {
  return (
    <main className="flex min-h-dvh items-center justify-center bg-[var(--canvas)] p-6 max-sm:p-0">
      <section
        aria-label={STEP_LABEL[step]}
        data-testid="onboarding-card"
        className="flex min-h-[760px] w-[400px] max-w-full flex-col gap-4 rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--paper)] p-6 pb-5 shadow-[var(--shadow-float)] max-sm:min-h-dvh max-sm:w-full max-sm:rounded-none max-sm:border-0 max-sm:shadow-none"
      >
        <div className="flex items-center gap-3">
          <HarbourMark size={30} />
          <Progress step={step} />
          <span className="flex-none text-xs font-medium uppercase tracking-wide text-[var(--ink-2)]">{STEP_LABEL[step]}</span>
        </div>
        <div className="grid h-32 flex-none place-items-center overflow-hidden rounded-[18px] bg-[var(--paper-2)]">
          <SectionPicture section={band ?? BAND[step]} size={128} width={352} />
        </div>
        <h1 className="text-[25px] font-bold leading-[1.2] tracking-[-0.02em] text-[var(--ink)]">{title}</h1>
        {children}
        {footer ? <div className="mt-auto flex flex-col gap-1">{footer}</div> : null}
      </section>
    </main>
  );
}

export function Lead({ children }: { children: ReactNode }) {
  return <p className="m-0 text-[15px] leading-[1.5] text-[var(--ink-2)]">{children}</p>;
}

export function Primary({ children, onClick, disabled, busy }: { children: ReactNode; onClick: () => void; disabled?: boolean; busy?: boolean }) {
  return (
    <Button variant="primary" size="lg" className="w-full" onClick={onClick} disabled={disabled || busy}>
      {busy ? <ChromeIcon name="loader" className="h-4 w-4 animate-spin" /> : null}
      {children}
    </Button>
  );
}

export function Ghost({ children, onClick, disabled }: { children: ReactNode; onClick: () => void; disabled?: boolean }) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      className="h-10 rounded-full text-[14px] font-medium text-[var(--ink-2)] outline-none hover:bg-[var(--paper-2)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50"
    >
      {children}
    </button>
  );
}

const CHOICE = 'flex w-full cursor-pointer text-left outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] rounded-2xl';
const chosen = (on: boolean) => (on ? 'bg-[var(--coral-soft)] shadow-[inset_0_0_0_1.5px_var(--coral-line)]' : 'bg-[var(--paper)] shadow-[inset_0_0_0_1px_var(--line-2)]');

/** The round tick that marks a chosen row: the only coral in a row. */
function Tick({ on }: { on: boolean }) {
  return (
    <span className={`ml-auto grid h-[22px] w-[22px] flex-none place-items-center rounded-full ${on ? 'bg-[var(--coral)] text-white' : 'shadow-[inset_0_0_0_1.6px_var(--line-2)]'}`} aria-hidden="true">
      {on ? <ChromeIcon name="check" className="h-3.5 w-3.5" /> : null}
    </span>
  );
}

/** A provider's badge: a glyph on a soft square. */
export function Badge({ children }: { children: ReactNode }) {
  return <span className="grid h-8 w-8 flex-none place-items-center rounded-[10px] bg-[var(--paper-3)] text-[var(--ink)]">{children}</span>;
}

/** A one-of-many tile (the mail provider). `wide` spans both columns. */
export function Tile({ badge, title, sub, on, wide, disabled, onClick }: { badge: ReactNode; title: string; sub: string; on: boolean; wide?: boolean; disabled?: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      aria-disabled={disabled || undefined}
      onClick={disabled ? undefined : onClick}
      className={`${CHOICE} ${chosen(on)} ${wide ? 'col-span-2 min-h-[58px] items-center gap-3 p-3' : 'min-h-[84px] flex-col gap-2 p-3'} ${disabled ? 'cursor-not-allowed opacity-60' : ''}`}
    >
      <span className={`flex items-center ${wide ? '' : 'w-full'}`}>
        {badge}
        {on && !wide ? <Tick on /> : null}
      </span>
      <span className="flex flex-col gap-0.5">
        <b className="text-sm font-semibold text-[var(--ink)]">{title}</b>
        <span className="text-xs leading-[1.35] text-[var(--ink-2)]">{sub}</span>
      </span>
    </button>
  );
}

/** A row in a many-of-many or one-of-many list. `multi` makes it a checkbox, else a radio. */
export function Row({ badge, title, sub, on, multi, tag, onClick }: { badge: ReactNode; title: string; sub: string; on: boolean; multi?: boolean; tag?: string; onClick: () => void }) {
  return (
    <button type="button" role={multi ? 'checkbox' : 'radio'} aria-checked={on} onClick={onClick} className={`${CHOICE} ${chosen(on)} min-h-[62px] items-center gap-3 px-3.5 py-2.5`}>
      {badge}
      <span className="flex min-w-0 flex-col gap-0.5">
        <b className="flex items-center gap-1.5 text-sm font-semibold text-[var(--ink)]">
          {title}
          {tag ? <span className="inline-flex h-5 items-center rounded-full bg-[var(--coral-soft)] px-2 text-[11px] font-semibold text-[var(--ink)]">{tag}</span> : null}
        </b>
        <span className="text-[12.5px] leading-[1.35] text-[var(--ink-2)]">{sub}</span>
      </span>
      <Tick on={on} />
    </button>
  );
}

/** A quiet note under the choices. */
export function Note({ children }: { children: ReactNode }) {
  return <div className="rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper-2)] px-3.5 py-2.5 text-[12.5px] leading-[1.45] text-[var(--ink-2)]">{children}</div>;
}

/** What went wrong, in words, where the person is looking. */
export function Problem({ children }: { children: ReactNode }) {
  return (
    <div role="alert" className="rounded-[var(--radius-tree)] border border-[var(--color-danger-border)] bg-[var(--color-danger-bg)] p-3 text-sm text-[var(--color-danger-fg)]">
      {children}
    </div>
  );
}
