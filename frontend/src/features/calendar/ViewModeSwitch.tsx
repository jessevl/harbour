/**
 * @file ViewModeSwitch.tsx
 * @description The calendar's view choice in the docked bar, next to the view menu: **Everything** (the household), **Mine** (my events and calendars, work included, without the family band, dinners, care and Everyone) and **Work** (the work and connected calendars and my own, without any Family calendar), each with an icon; **Custom** shows only while the switches in the pane were changed by hand, and a press on another choice sets them. Below 690 px of bar only the icons show (an open event panel at 1440 px leaves about 800). `v` cycles the choices (Calendar shortcuts).
 * Used by: useCalendarTools (the calendar's docked bar).
 */
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';
import { viewMode, type ViewMode } from '@/lib/calendarFilter';
import { useCalendarStore } from '@/stores/calendarStore';
import { useOthers } from './useOthers';

const CHOICES: ReadonlyArray<{ id: ViewMode; label: string; line: LineName }> = [
  { id: 'everything', label: 'Everything', line: 'family' },
  { id: 'mine', label: 'Mine', line: 'user' },
  { id: 'work', label: 'Work', line: 'work' },
  { id: 'custom', label: 'Custom', line: 'filter' },
];
export function ViewModeSwitch() {
  const toggles = useCalendarStore((s) => s.toggles);
  const setViewMode = useCalendarStore((s) => s.setViewMode);
  const others = useOthers();
  const mode = viewMode(toggles, others);
  return (
    <div role="radiogroup" aria-label="View" className="mr-2 @max-[820px]/bar:mr-1 inline-flex h-9 items-center gap-0.5 rounded-full bg-[var(--hover)] p-0.5">
      {CHOICES.filter((choice) => choice.id !== 'custom' || mode === 'custom').map((choice) => (
        <button
          key={choice.id}
          type="button"
          role="radio"
          aria-checked={mode === choice.id}
          aria-label={choice.label}
          title={choice.label}
          onClick={() => setViewMode(choice.id, others)}
          className={`inline-flex h-8 items-center justify-center gap-1.5 rounded-full px-2.5 @max-[820px]/bar:gap-1 @max-[820px]/bar:px-2 text-[13px] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${mode === choice.id ? 'bg-[var(--paper)] font-semibold text-[var(--ink)] shadow-[var(--shadow-pill)]' : 'text-[var(--ink-2)] hover:text-[var(--ink)]'}`}
        >
          <LineIcon name={choice.line} size={16} inherit />
          <span aria-hidden="true" className="@max-[690px]/bar:hidden">
            {choice.label}
          </span>
        </button>
      ))}
    </div>
  );
}
