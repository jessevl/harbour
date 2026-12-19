/**
 * @file CarMark.tsx
 * @description The small car icon of an event that needs the household's car. It takes the ink of the block or chip around it and carries its own accessible name, so it reads in a list of buttons. When another event needs the car at the same time it becomes the clash mark: the car with "!" on a paper pill in red ink, named so, on both events. Nothing is blocked; the panel says who else needs it.
 * Used by: the calendar's blocks, Lanes chips, month chips and the phone's event list.
 */
import { LineIcon } from '@frameer/icons/LineIcon';
import { CAR_CLASH, NEEDS_THE_CAR } from '@/lib/eventPeople';

export function CarMark({ size = 14, className = '', clash = false }: { size?: number; className?: string; clash?: boolean }) {
  if (!clash) return <LineIcon name="car" size={size} inherit aria-label={NEEDS_THE_CAR} className={`flex-shrink-0 ${className}`} />;
  return (
    <span role="img" aria-label={CAR_CLASH} data-testid="car-clash" className={`inline-flex flex-shrink-0 items-center gap-px rounded-full bg-[var(--paper)] px-[3px] text-[var(--hue-red-ink)] ${className}`}>
      <LineIcon name="car" size={size} inherit />
      <span aria-hidden="true" className="text-[11px] font-bold leading-none">!</span>
    </span>
  );
}
