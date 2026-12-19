/**
 * @file CareRow.tsx
 * @description The calendar's Care rows and the care line they are made of, drawn as the Dinner row is and sitting just above it: one compact row per child, the gutter holding the child's first name and each day a plain cell with a left rule. A day's care is one line, a button like a planned dinner: the dot of who drops off, the place or the kind ("De Berkhof", "At Oma’s"), "AM" or "PM" for part of a day (a full day says nothing more), and the dot of who picks up. A day with a morning and an afternoon in different places stacks two buttons, the drop-off dot on the first and the pick-up dot on the last. A dot is the person's initial in their colour, "?" (dashed, gray) for nobody yet, and dashed in the person's colour for a helper who has been asked. Each button's name says the whole day in words and opens the care day. A child with no care in the shown days has no row. Lanes use the line alone in a child's cell.
 * Used by: the week and day views (TimeGrid) and the Lanes view.
 */
import { useContextMenu, type ContextMenuItem } from '@frameer/components';
import type { CareDot, CareRowItem, CareRowLine } from '@/lib/careRow';
import { hueVar } from '@/lib/hue';

export interface CareLineItem extends CareRowLine {
  onOpen: () => void;
  /** The right-click menu of one of the day's items (careItemMenu); without it the browser's own menu shows. */
  menu?: (item: CareRowItem) => ContextMenuItem[];
}

/** Part of a day in the compact line; the button's name and tooltip keep the whole words. */
const SHORT_PART: Readonly<Record<string, string>> = { Morning: 'AM', Afternoon: 'PM' };

function Dot({ dot, kind }: { dot: CareDot; kind: 'drop' | 'pick' }) {
  const style = dot.hue
    ? dot.asked
      ? { color: hueVar(dot.hue, 'ink'), border: `1.5px dashed ${hueVar(dot.hue, 'stroke')}` }
      : { background: hueVar(dot.hue, 'fill'), color: hueVar(dot.hue, 'ink'), boxShadow: `inset 0 0 0 1.5px ${hueVar(dot.hue, 'stroke')}` }
    : { color: 'var(--ink-2)', border: '1.5px dashed var(--ink-2)' };
  return (
    <span aria-hidden="true" data-dot={kind} data-avatar="" className="inline-flex h-4 w-4 flex-shrink-0 items-center justify-center rounded-full text-[9.5px] font-semibold leading-none" style={style}>
      {dot.initial}
    </span>
  );
}

function CareItem({ line, item }: { line: CareLineItem; item: CareRowItem }) {
  const context = useContextMenu(() => line.menu?.(item) ?? [], { label: `Actions for ${line.full}` });
  return (
    <>
      <button
        type="button"
        onClick={line.onOpen}
        {...context.triggerProps}
        title={line.full}
        data-testid="care-line"
        data-care-line={item.key}
        className={`flex h-6 w-full min-w-0 items-center gap-[5px] rounded-md px-0.5 text-left text-[12px] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${context.isOpen ? 'ring-2 ring-[var(--coral-line)]' : ''}`}
      >
        {item.drop ? <Dot dot={item.drop} kind="drop" /> : null}
        <span aria-hidden="true" className="min-w-0 truncate font-medium text-[var(--ink)]">
          {item.title}
        </span>
        {item.part === 'Full day' ? null : (
          <span aria-hidden="true" className="flex-shrink-0 text-[11.5px] text-[var(--ink-2)]">
            {SHORT_PART[item.part] ?? item.part}
          </span>
        )}
        {item.pick ? <Dot dot={item.pick} kind="pick" /> : null}
        <span className="sr-only">{line.full}</span>
      </button>
      {context.menu}
    </>
  );
}

/** A child's care on one day: one button per place, stacked. */
export function CareLine({ line }: { line: CareLineItem }) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      {line.items.map((item) => (
        <CareItem key={item.key} line={line} item={item} />
      ))}
    </div>
  );
}

interface Props {
  days: readonly string[];
  /** The children in the order of the household, whose People toggle is on. */
  kids: readonly string[];
  lines: ReadonlyMap<string, readonly CareLineItem[]>;
  /** CSS grid columns shared with the day headers and the hours. */
  columns: string;
}

export function CareRow({ days, kids, lines, columns }: Props) {
  const rows = kids.flatMap((child) => {
    const found = days.map((day) => lines.get(day)?.find((line) => line.child === child));
    const first = found.find((line) => line !== undefined);
    return first ? [{ child, name: first.name, found }] : [];
  });
  return (
    <>
      {rows.map((row) => (
        <div key={row.child} role="group" aria-label={`Care of ${row.name}`} data-days-row="" className="grid border-t border-[var(--line)]" style={{ gridTemplateColumns: columns }}>
          <span className="truncate pt-[7px] text-[11.5px] text-[var(--ink-2)]">{row.name}</span>
          {days.map((day, i) => {
            const line = row.found[i];
            return (
              <div key={day} className="min-w-0 border-l border-[var(--line)] px-1.5 py-[3px]">
                {line ? <CareLine line={line} /> : null}
              </div>
            );
          })}
        </div>
      ))}
    </>
  );
}
