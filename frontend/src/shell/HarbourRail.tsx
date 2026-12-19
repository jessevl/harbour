/**
 * @file HarbourRail.tsx
 * @description Harbour's rail: Frameer's `Rail` with the Harbour mark (it leads home and turns while syncing), a Search button that opens the command palette (as in Drift and Lighthouse), the sections (Mail, Calendar, Contacts), and at the foot Frameer's `RailFoot` (the app switcher when Yard told Harbour of other apps, the settings gear, then the person's avatar last, as in every suite app). Mail and Calendar take drops (a contact starts a mail; a mail makes an event, and held over Calendar it unfolds a month), through Frameer's `renderSection` slot. Resting the pointer on the sections opens the floating pane when the pane is not docked (`hover`, from the pane state).
 * Why here: the drops, the mark and the footer are Harbour's; the rail's geometry and the active circle are Frameer's.
 *
 * Used by: the app shell.
 */
import { useEffect, useRef, useState, type ReactElement } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { toastError } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import { Rail, RailFoot, RailLink, type RailSection } from '@frameer/shell/parts';
import { RAIL_BUTTON } from '@frameer/shell/railStyles';
import type { PaneHover } from '@frameer/shell/parts';
import { HarbourMark } from '@/brand/HarbourMark';
import type { DragPayload } from '@/lib/dnd/payload';
import { draftEventFromDrop, draftMailTo, isMailPayload } from '@/lib/dnd/railDrops';
import { useDropTarget } from '@/lib/dnd/useDnd';
import { useToday } from '@/lib/useToday';
import { useDragStore } from '@/stores/dragStore';
import { useSyncStore } from '@/stores/syncStore';
import { RailDropMonth } from '@/ui/RailDropMonth';
import { HarbourAccount } from './HarbourAccount';
import { MOD_KEY } from '@frameer/lib/shortcuts';
import { NAV_SECTIONS, SECTIONS, type SectionId } from './sections';
import { AppSwitcher, useSuiteApps } from '@frameer/shell/parts';
import { loadSuiteApps } from '@/api/suiteApi';

/** How long a mail rests on the Calendar button before the month unfolds. */
const MONTH_MS = 400;

/** A section's button wrapped as a drop target. Mail takes a contact (a new mail to them); Calendar takes a mail, and after 400 ms over it unfolds a month to drop it on a day. */
function DropSection({ id, link }: { id: SectionId; link: ReactElement }) {
  const navigate = useNavigate();
  const today = useToday();
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [month, setMonth] = useState<{ top: number; right: number } | null>(null);
  const button = useRef<HTMLDivElement>(null);
  const dragging = useDragStore((s) => s.payload !== null);

  const clear = () => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
  };
  useEffect(() => clear, []);

  const openCalendar = (day: string, payload: DragPayload) => {
    void draftEventFromDrop(payload, day).then((ok) => {
      if (ok) void navigate({ to: '/calendar' });
      else toastError('That mail could not be opened to make an event.');
    });
  };

  const drop = useDropTarget({
    id: `rail:${id}`,
    verdict: (payload) => {
      if (id === 'calendar' && isMailPayload(payload)) return { hint: 'Make an event from this mail today', refused: false };
      if (id === 'mail' && payload.kind === 'contact') return { hint: `Write to ${payload.name}`, refused: false };
      return null;
    },
    onHover: (hovering) => {
      clear();
      if (hovering && id === 'calendar') {
        timer.current = setTimeout(() => {
          const box = button.current?.getBoundingClientRect();
          if (box) setMonth({ top: box.top, right: box.right });
        }, MONTH_MS);
      }
    },
    onDrop: (payload) => {
      if (id === 'calendar') openCalendar(today, payload);
      else if (id === 'mail') {
        void draftMailTo(payload).then((draft) => {
          if (draft) void navigate({ to: '/mail/compose/$draftId', params: { draftId: draft } });
          else toastError('That mail could not be started.');
        });
      }
    },
  });

  return (
    <div ref={button} {...drop} className="rounded-full">
      {link}
      {month && dragging ? <RailDropMonth anchor={month} today={today} onDrop={openCalendar} /> : null}
    </div>
  );
}

const asRail = (id: SectionId): RailSection => ({ id, label: SECTIONS[id].label, line: SECTIONS[id].line, to: SECTIONS[id].to });

export function HarbourRail({ activeSection, hover, onSearch }: { activeSection: SectionId; hover: PaneHover; onSearch: () => void }) {
  const syncing = useSyncStore((s) => s.isSyncing);
  const apps = useSuiteApps(loadSuiteApps);
  return (
    <Rail
      mark={<HarbourMark size={38} syncing={syncing} />}
      markLabel="Harbour, go home"
      markHref="/"
      sections={NAV_SECTIONS.map(asRail)}
      activeId={activeSection}
      hover={hover}
      leading={
        <button type="button" onClick={onSearch} aria-label={`Search (${MOD_KEY}+K)`} title={`Search (${MOD_KEY}+K)`} aria-haspopup="dialog" className={RAIL_BUTTON}>
          <LineIcon name="search" size={22} />
        </button>
      }
      renderSection={(section, link) => <DropSection id={section.id as SectionId} link={link} />}
      footer={
        <RailFoot apps={<AppSwitcher current="harbour" apps={apps} />} settings={<RailLink section={asRail('settings')} active={activeSection === 'settings'} />} account={<HarbourAccount />} />
      }
    />
  );
}
