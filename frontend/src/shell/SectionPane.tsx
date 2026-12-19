/**
 * @file SectionPane.tsx
 * @description The 230 px pane next to the rail: its rows, under the heading row the frame draws in line with the docked bar (`SectionPaneHeading`: the section's name, the sync dot after it while the pane docks, and Write mail in Mail; the phone's drawer has its own title). Mail lists its groups under kickers; Calendar shows its mini month and the People toggles (features/calendar); Contacts its folders. Settings lists its pages (search box, then You, Mail, Calendar, Family, and Connections and server, as plain icons). Each pane part is a lazy chunk, fetched when the browser is idle and drawn as placeholder rows until it is in. The current row has a coral-soft fill, coral ink and a hairline ring.
 *
 * Used by: the app shell (docked, floating and in the phone's drawer).
 */
import { Suspense, useEffect, type ReactNode } from 'react';
import { useLocation } from '@tanstack/react-router';
import { ChromeIcon } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import { AppLink } from '@frameer/shell/AppLink';
import { PaneHeading } from '@frameer/shell/parts';
import { useBoxDrop } from '@/lib/dnd/useMailDrops';
import { useAuthStore } from '@/stores/authStore';
import { SETTINGS_LABELS, settingsHref, visibleGroups } from '@/lib/settingsSections';
import { SETTING_ENTRIES } from '@/lib/settingsSearch';
import { SettingsNav as KitSettingsNav } from '@frameer/settings/nav';
import { useSettingsViewer } from '@/stores/mePerson';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMailPaneStore, type PaneSection } from '@/stores/mailPaneStore';
import { useSavedSearchStore } from '@/stores/savedSearchStore';
import { whenIdle } from '@/lib/whenIdle';
import { readyChunk } from '@/lib/readyChunk';
import { getSection, rowIsCurrent, type PaneGroup, type PaneRow, type SectionId } from './sections';

const ROW = 'icon-hv flex h-[var(--tree-row-h)] min-w-0 items-center gap-[9px] rounded-[var(--radius-tree)] px-2 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const CURRENT = 'bg-[var(--coral-soft)] font-medium text-[var(--coral-ink)] shadow-[inset_0_0_0_1px_var(--coral-line)]';
const IDLE = 'text-[var(--ink)] hover:bg-[var(--hover)]';

const mailPane = () => import('@/features/mail/MailPane');

/** The calendar's mini month and People toggles (a lazy chunk with the calendar's sync layer). */
const calendarPane = readyChunk(() => import('@/features/calendar/CalendarPane').then((m) => m.CalendarPane));
/** The mail accounts, each opening to its folders in place (a lazy chunk with the mail store). */
const mailAccounts = readyChunk(() => import('@/features/mail/MailAccountTree').then((m) => m.MailAccounts));
/** The folders pinned from any account. */
const pinnedFolders = readyChunk(() => import('@/features/mail/PinnedFolders').then((m) => m.PinnedFolders));
/** The counts of Drafts and Scheduled, and the button that starts a new mail. */
const mailCount = readyChunk(() => mailPane().then((m) => m.MailCount));
const writeMailButton = readyChunk(() => mailPane().then((m) => m.WriteMailButton));
/** The address book's folders, Duplicates and Coming up (a lazy chunk with the contacts sync layer). */
const contactsPane = readyChunk(() => import('@/features/contacts/ContactsPane').then((m) => m.ContactsPane));

const CalendarPane = calendarPane.Component;
const MailAccounts = mailAccounts.Component;
const PinnedFolders = pinnedFolders.Component;
const MailCount = mailCount.Component;
const WriteMailButton = writeMailButton.Component;
const ContactsPane = contactsPane.Component;

let preloading = false;

/** Fetches every pane's chunk once the browser is idle after the first paint, so a section's pane draws at once. */
function usePreloadPanes() {
  useEffect(() => {
    if (preloading) return;
    return whenIdle(() => {
      preloading = true;
      for (const chunk of [calendarPane, mailAccounts, pinnedFolders, contactsPane]) void chunk.preload();
    });
  }, []);
}

/** What a pane part shows while its chunk loads: plain rows the pane's height (no shimmer), never nothing. */
function PaneRowsPlaceholder({ rows }: { rows: number }) {
  return (
    <ul aria-hidden="true" className="flex flex-col gap-0.5" data-testid="pane-placeholder">
      {Array.from({ length: rows }, (_, i) => (
        <li key={i} className="flex h-[var(--tree-row-h)] items-center px-2">
          <span className="h-3 rounded-full bg-[var(--paper-3)]" style={{ width: `${55 + ((i * 17) % 35)}%` }} />
        </li>
      ))}
    </ul>
  );
}

function Kicker({ title }: { title: string }) {
  return <h3 className="px-2 pb-1 pt-3.5 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">{title}</h3>;
}

/** A section heading of the mail sidebar: a button with a chevron that folds the section (the sidebar keeps which are folded, per person on this device). */
function FoldKicker({ title, section }: { title: string; section: PaneSection }) {
  const folded = useMailPaneStore((s) => s.folded[section] === true);
  return (
    <h3 className="px-0 pb-1 pt-3.5">
      <button
        type="button"
        aria-expanded={!folded}
        onClick={() => useMailPaneStore.getState().toggleSection(section)}
        className="flex w-full max-md:min-h-11 items-center gap-1 rounded-[var(--radius-tree)] px-2 text-left text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
      >
        <span className="flex-1">{title}</span>
        <ChromeIcon name={folded ? 'chevronRight' : 'chevronDown'} size={12} />
      </button>
    </h3>
  );
}

/** A row: a link, current while its page is open. */
function Row({ row, current }: { row: PaneRow; current: boolean }) {
  const drop = useBoxDrop(row.id === 'inbox' || row.id === 'archive' || row.id === 'spam' || row.id === 'trash' ? row.id : null);
  return (
    <li {...drop}>
      <AppLink href={row.to} aria-current={current ? 'page' : undefined} className={`${ROW} ${current ? CURRENT : IDLE}`}>
        <LineIcon name={row.line} size={18} className="flex-shrink-0" />
        <span className="min-w-0 flex-1 truncate">{row.label}</span>
        {row.id === 'drafts' || row.id === 'scheduled' ? (
          <Suspense fallback={null}>
            <MailCount which={row.id} />
          </Suspense>
        ) : null}
      </AppLink>
    </li>
  );
}

function Group({ group, first }: { group: PaneGroup; first: boolean }) {
  const { pathname } = useLocation();
  const household = useHouseholdStore((s) => s.household);
  const me = useAuthStore((s) => s.me?.id);
  const folded = useMailPaneStore((s) => (group.fold ? s.folded[group.fold] === true : false));
  const pinned = useMailPaneStore((s) => s.pins.length);
  const searches = useSavedSearchStore((s) => s.searches.length);
  const adult = household?.people.find((person) => person.id === me)?.role === 'adult';
  useEffect(() => {
    if (group.fold) useMailPaneStore.getState().load(me ?? '');
  }, [group.fold, me]);
  // Saved searches are kept on the server, per person; only adults have mail.
  useEffect(() => {
    if (group.mail === 'pinned' && adult && me) void useSavedSearchStore.getState().load(me);
  }, [group.mail, adult, me]);
  if (group.mail === 'pinned' && pinned + searches === 0) return null;
  return (
    <section aria-label={group.title ?? 'Pages'} className="flex flex-col">
      {group.title ? group.fold ? <FoldKicker title={group.title} section={group.fold} /> : <Kicker title={group.title} /> : null}
      {folded ? null : (
        <ul className={`flex flex-col gap-0.5 ${!group.title && !group.mail && !first ? 'mt-2' : ''}`}>
          {group.mail ? (
            <Suspense fallback={<PaneRowsPlaceholder rows={group.mail === 'accounts' ? 2 : 1} />}>{group.mail === 'pinned' ? <PinnedFolders /> : <MailAccounts />}</Suspense>
          ) : null}
          {group.rows.map((row) => <Row key={row.id} row={row} current={rowIsCurrent(row, pathname)} />)}
        </ul>
      )}
    </section>
  );
}

/** The panes the sections draw themselves (a lazy chunk each), with placeholder rows while the chunk loads. */
function OwnPane({ section }: { section: 'calendar' | 'contacts' }) {
  return (
    <Suspense fallback={<PaneRowsPlaceholder rows={10} />}>
      {section === 'calendar' ? <CalendarPane /> : <ContactsPane />}
    </Suspense>
  );
}

/** The sections other than Settings: Mail's groups under their kickers, or the section's own pane. */
function GroupsNav({ section }: { section: Exclude<SectionId, 'settings'> }) {
  const def = getSection(section);
  return (
    <nav aria-label={def.label} className="-mx-2.5 min-h-0 flex-1 overflow-y-auto px-2.5 py-0.5">
      {section === 'mail' ? def.groups.map((group, index) => <Group key={group.title ?? group.mail ?? group.rows[0]?.id} group={group} first={index === 0} />) : <OwnPane section={section} />}
    </nav>
  );
}

/** The search box and the pages the person may see (or the matching settings), with plain icons: Frameer's settings kit. */
function SettingsNav() {
  return <KitSettingsNav groups={visibleGroups(useSettingsViewer())} entries={SETTING_ENTRIES} labels={SETTINGS_LABELS} href={settingsHref} />;
}

/** The pane's heading, drawn by the frame in line with the docked bar: the section's name, and Write mail in Mail. */
export function SectionPaneHeading({ section, status }: { section: SectionId; status?: ReactNode }) {
  return (
    <PaneHeading
      title={getSection(section).label}
      status={status}
      actions={
        section === 'mail' ? (
          <Suspense fallback={null}>
            <WriteMailButton />
          </Suspense>
        ) : null
      }
    />
  );
}

export function SectionPane({ section }: { section: SectionId }) {
  usePreloadPanes();
  return (
    <div className="flex h-full w-full flex-col px-2.5 pb-3 pt-2.5 [--icon-bg:var(--paper-2)]" data-testid="pane">
      {section === 'settings' ? <SettingsNav /> : <GroupsNav section={section} />}
    </div>
  );
}
