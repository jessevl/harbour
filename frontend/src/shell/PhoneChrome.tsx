/**
 * @file PhoneChrome.tsx
 * @description Harbour's phone chrome: Frameer's `PhoneHeader` with the Harbour mark (30 px; inside a nested page a chevron-only back button, labelled for the parent), the title (the name of the thing the page shows, or the section's phone name) with the sync dot after it (the Mail list has the compact title in the header row instead, to give its height to the mail), and two tools (the section's pane in a drawer, the details sheet) before the account; and Frameer's `PhoneTabBar` with Mail and Calendar, the create button in the middle (Frameer's `StageCreateButton`: the page names its action with `useStageCreate`: Write a mail, New event, New contact; Settings has none and leaves the slot empty), then People (the contacts) and Settings. Following a tab closes the pane's drawer.
 *
 * Used by: the app shell's phone layout.
 */
import { useLocation, useRouter } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons/LineIcon';
import { AppLink } from '@frameer/shell/AppLink';
import { PhoneHeader, PhoneTabBar, PhoneTool, StageCreateButton, useStageStore, type PhoneTab } from '@frameer/shell/parts';
import { HarbourMark } from '@/brand/HarbourMark';
import { useNavigationStore } from '@/stores/navigationStore';
import { useUIStore } from '@/stores/uiStore';
import { ChromeIcon } from '@frameer/components/ui/ChromeIcons';
import { crumbsFor, getSection, NAV_SECTIONS, SECTIONS, sectionOfPath, type SectionId } from './sections';
import { HarbourAccount } from './HarbourAccount';
import { SyncStatus } from './SyncStatus';

/** The title of the page: the name of the thing it shows, or the section's phone name. */
function useTitle(): { title: string; nested: boolean; parent: string } {
  const { pathname } = useLocation();
  const detail = useStageStore((s) => s.crumb);
  const crumbs = crumbsFor(pathname, detail);
  const last = crumbs[crumbs.length - 1];
  const section = getSection(sectionOfPath(pathname));
  const nested = crumbs.length > 1;
  const parent = !nested ? '' : crumbs.length === 2 ? (section.phoneLabel ?? section.label) : (crumbs[crumbs.length - 2]?.label ?? section.label);
  return { title: nested ? (last?.label ?? '') : (section.phoneLabel ?? section.label), nested, parent };
}

export function HarbourPhoneHeader({ onBrowse, browseLabel }: { onBrowse?: () => void; browseLabel?: string }) {
  const { pathname } = useLocation();
  const router = useRouter();
  const { title, nested, parent } = useTitle();
  const toggleDetails = useNavigationStore((s) => s.toggleSidePanel);
  // The toggle is for a sheet that is open: with none open (the page's panel content stays registered after the sheet closes) there is nothing to toggle.
  const sheetOpen = useNavigationStore((s) => s.sidePanelOpen);
  const detailsFilled = useStageStore((s) => s.panelTitle !== null) && sheetOpen;
  // The mail list gives its height to the mail: no large title at rest, the compact title sits in the header row (the box and its chips are on the list's own band).
  // The calendar's own bar names the period ("December 2026") and the day starts higher without the large title.
  const mailList = sectionOfPath(pathname) === 'mail' && !nested;
  const compact = mailList || (sectionOfPath(pathname) === 'calendar' && !nested);
  return (
    <PhoneHeader
      title={title}
      compact={compact}
      scrollKey={pathname}
      back={nested ? { label: `Back to ${parent}`, onClick: () => router.history.back() } : undefined}
      leading={
        <AppLink href="/" aria-label="Harbour, go home" className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[var(--radius-thumb)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] focus-visible:outline-none">
          <HarbourMark size={30} variant="flat" />
        </AppLink>
      }
      status={<SyncStatus />}
      tools={
        <>
          {onBrowse && !mailList ? (
            <PhoneTool label={browseLabel ?? 'Browse'} onClick={onBrowse} aria-haspopup="dialog">
              <LineIcon name="list" size={19} inherit />
            </PhoneTool>
          ) : null}
          {detailsFilled ? (
            <PhoneTool label="Details" onClick={toggleDetails}>
              <ChromeIcon name="panelRight" className="h-[19px] w-[19px]" />
            </PhoneTool>
          ) : null}
          <HarbourAccount sheet />
        </>
      }
    />
  );
}

/** The phone's tabs: the sections, then Settings at the far right, so the create button sits in the middle (two tabs each side). */
const PHONE_TABS: readonly SectionId[] = [...NAV_SECTIONS, 'settings'];

export function HarbourPhoneTabs({ activeSection }: { activeSection: SectionId }) {
  const setDrawerOpen = useUIStore((s) => s.setDrawerOpen);
  const tabs: PhoneTab[] = PHONE_TABS.map((id) => ({ id, label: SECTIONS[id].phoneLabel ?? SECTIONS[id].label, line: SECTIONS[id].line, href: SECTIONS[id].to }));
  return <PhoneTabBar tabs={tabs} activeId={activeSection} create={<StageCreateButton />} createAt={2} onNavigate={() => setDrawerOpen(false)} />;
}
