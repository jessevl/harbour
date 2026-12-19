/**
 * @file sections.ts
 * @description Harbour's sections: what the rail and the phone's tabs list (Mail, Calendar, Contacts, in that order; "People" on the phone), the groups of the Mail pane (Pinned, All accounts, Accounts with the folders under each account, Rules and Saved replies), which section a path belongs to, which have a side panel, and the breadcrumb. Care and Meals are not sections: the handoffs and the dinners are on the calendar, and the care plan is Settings › Care plan. Settings is a section too; its pages are in lib/settingsSections.ts. Every section has a pane.
 *
 * Used by: the rail, the pane, the phone tab bar, the breadcrumb and the section routes.
 */
import type { LineName } from '@frameer/icons/LineIcon';
import type { PictureSection } from '@/pictures';
import { SETTINGS_LABELS, isSettingsSection } from '@/lib/settingsSections';

export type SectionId = 'mail' | 'calendar' | 'contacts' | 'settings';

/** A row of the Mail pane. */
export interface PaneRow {
  id: string;
  label: string;
  line: LineName;
  /** Where the row leads. */
  to: string;
  /** Another path the row is current on too (the Inbox is current under its Updates, `/mail/updates`). */
  also?: string;
}

/** A group of pane rows under a kicker. */
export interface PaneGroup {
  title?: string;
  rows: readonly PaneRow[];
  /** The group lists the pinned folders or the mail accounts, each with its folders under it (features/mail), instead of rows. */
  mail?: 'pinned' | 'accounts';
  /** The heading is a button that folds the group (the mail sidebar keeps which are folded). */
  fold?: 'pinned' | 'all' | 'accounts';
}

export interface SectionDef {
  id: SectionId;
  label: string;
  /** The name on the phone's tab bar and large title when it differs ("Contacts" is "People" on a phone). */
  phoneLabel?: string;
  /** Where the rail entry and the tab lead. */
  to: string;
  /** The line icon of the rail and the tab bar. */
  line: LineName;
  /** The clay picture of the section's empty state. */
  picture: PictureSection;
  /** What the stage says while it has nothing to show. */
  empty: { title: string; description: string };
  /** The pane's rows under kickers: Mail's only, since the other sections draw their own pane. */
  groups: readonly PaneGroup[];
}

const row = (id: string, label: string, line: LineName, to: string, also?: string): PaneRow => ({ id, label, line, to, ...(also ? { also } : {}) });

export const SECTIONS: Readonly<Record<SectionId, SectionDef>> = {
  mail: {
    id: 'mail',
    label: 'Mail',
    to: '/mail',
    line: 'letter',
    picture: 'mail',
    empty: { title: 'No mail account yet', description: 'Harbour reads and sends mail through each person’s own provider, and turns it into plans. Add an account in Settings.' },
    groups: [
      { title: 'Pinned', rows: [], mail: 'pinned', fold: 'pinned' },
      {
        title: 'All accounts',
        fold: 'all',
        rows: [
          row('inbox', 'Inbox', 'inbox', '/mail/inbox', '/mail/updates'),
          row('snoozed', 'Snoozed', 'upcoming', '/mail/snoozed'),
          row('drafts', 'Drafts', 'rename', '/mail/drafts'),
          row('scheduled', 'Scheduled', 'recent', '/mail/scheduled'),
          row('waiting', 'Waiting for reply', 'bell', '/mail/waiting'),
          row('sent', 'Sent', 'upload', '/mail/sent'),
          row('archive', 'Archive', 'archive', '/mail/archive'),
          row('spam', 'Spam', 'shield', '/mail/spam'),
          row('trash', 'Trash', 'trash', '/mail/trash'),
        ],
      },
      { title: 'Accounts', rows: [], mail: 'accounts', fold: 'accounts' },
      { rows: [row('rules', 'Rules', 'filter', '/mail/rules'), row('replies', 'Saved replies', 'journal', '/mail/replies')] },
    ],
  },
  calendar: {
    id: 'calendar',
    label: 'Calendar',
    to: '/calendar',
    line: 'calendar',
    picture: 'calendar',
    empty: { title: 'Nothing on the calendar yet', description: 'Day, week, month and lanes for the whole household, kept on your phones through CalDAV.' },
    groups: [],
  },
  contacts: {
    id: 'contacts',
    label: 'Contacts',
    phoneLabel: 'People',
    to: '/contacts',
    line: 'contacts',
    picture: 'contacts',
    empty: { title: 'No contacts yet', description: 'The family address book: homes and people, kept on your phones through CardDAV.' },
    groups: [],
  },
  settings: {
    id: 'settings',
    label: 'Settings',
    to: '/settings',
    line: 'settings',
    picture: 'settings',
    empty: { title: 'Settings', description: 'Pick a page from the list.' },
    // The settings pane has its own groups (lib/settingsSections.ts).
    groups: [],
  },
};

/** The sections the rail and the phone's tabs list, in order (Settings sits at the rail's foot and in the phone's tools pill). */
export const NAV_SECTIONS: readonly SectionId[] = ['mail', 'calendar', 'contacts'];

export function getSection(id: SectionId): SectionDef {
  return SECTIONS[id];
}

/** Which section a path belongs to; an unknown path counts as the Calendar, where the index leads. */
export function sectionOfPath(pathname: string): SectionId {
  const first = pathname.split('/')[1] ?? '';
  switch (first) {
    case 'mail':
    case 'contacts':
    case 'settings':
      return first;
    default:
      return 'calendar';
  }
}

/** True on the screens where the side panel does something: the calendar (an event, a new event, a dinner, a care day; not Recently deleted). Mail, Contacts and Settings have no panel and no toggle. */
export function hasSidePanel(pathname: string): boolean {
  if (pathname.startsWith('/calendar/deleted')) return false; // Recently deleted is a list, with no event to open
  return sectionOfPath(pathname) === 'calendar';
}

/** The window width below which the side panel floats over the stage: the calendar's panel, the only one, always floats (a sheet on the right, the week keeps its width and its labels). */
export const PANEL_FLOATS_BELOW = 100000;

export interface Crumb {
  label: string;
  href?: string;
}

/** The breadcrumb of a path: the section, then the settings page or the one thing a page named (`detail`). */
/** Whether a pane row is the current one on `pathname`: its own path or below it, or the other path it stands for. */
export function rowIsCurrent(row: Pick<PaneRow, 'to' | 'also'>, pathname: string): boolean {
  return [row.to, row.also].some((to) => to !== undefined && (pathname === to || pathname.startsWith(`${to}/`)));
}

export function crumbsFor(pathname: string, detail: string | null): Crumb[] {
  const id = sectionOfPath(pathname);
  const section = SECTIONS[id];
  const crumbs: Crumb[] = [{ label: section.label, href: section.to }];
  if (id === 'settings') {
    const page = pathname.split('/')[2] ?? '';
    if (isSettingsSection(page)) crumbs.push({ label: SETTINGS_LABELS[page] });
  }
  if (detail) crumbs.push({ label: detail });
  return crumbs;
}
