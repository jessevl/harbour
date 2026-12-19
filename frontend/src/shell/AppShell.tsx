/**
 * @file AppShell.tsx
 * @description The signed-in app, by width. From 768 px Frameer's desktop frame (AppFrame): the rail on the canvas, then one paper card with the docked pane (from 1100 px) and the stage, the stage and the side panel under one docked bar that leaves the pane out. From 768 to 1100 px, and when the pane is collapsed (Ctrl or Cmd + backslash), the pane floats over the stage from the card's left edge. The docked pane (one width for every section) and the side panel have dividers that resize them, kept on this device (ui/paneWidths). Below 768 px the phone shell: a header with a large title and a tools pill, the stage, and a floating tab bar (Mail, Calendar, People); the pane is a drawer and the side panel a sheet. A page that throws shows a calm retry instead of a blank stage, and `?` opens the shortcuts sheet.
 * Frameer supplies the shell parts (the desktop frame, the pane state, floating pane, side panel, stage tools); Harbour supplies the sections, the rail's drops, the breadcrumb and the pane contents.
 *
 * Used by: the root layout.
 */
import { Suspense, useCallback, useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { Outlet, useLocation, useRouter } from '@tanstack/react-router';
import { ErrorBoundary } from '@frameer/components';
import { ShortcutsSheet } from '@/ui/ShortcutsSheet';
import { MobileDrawer } from '@frameer/shell/MobileDrawer';
import { AppFrame, SidePanel, StageToolsProvider, useStageStore, usePaneFromStore } from '@frameer/shell/parts';
import { useMediaQuery } from '@frameer/hooks/useMobileDetection';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { usePaper } from '@frameer/lib/paper';
import { paletteChunk } from './paletteChunk';
import { SectionPicture } from '@/pictures';
import { trackConnectivity } from '@/stores/syncStore';
import { useSyncEngine } from '@/sync/useSyncEngine';
import { useHouseholdStore } from '@/stores/householdStore';
import { useUIStore } from '@/stores/uiStore';
import { useNavigationStore } from '@/stores/navigationStore';
import { ChromeIcon } from '@frameer/components/ui/ChromeIcons';
import { GO_TARGETS } from '@/lib/goTargets';
import { SHORTCUT_ROWS, shortcuts, useShortcut } from '@/lib/shortcuts';
import { HarbourRail } from './HarbourRail';
import { NavigationBlocker } from './NavigationBlocker';
import { HarbourPhoneHeader, HarbourPhoneTabs } from './PhoneChrome';
import { SectionPane, SectionPaneHeading } from './SectionPane';
import { PANEL_FLOATS_BELOW, getSection, hasSidePanel, sectionOfPath } from './sections';
import { ServerBanner } from './ServerBanner';
import { StageBar } from './StageBar';
import { stageKey } from '@/lib/stageKey';
import { SyncStatus } from './SyncStatus';
import { useServerBannerVisible } from './useServerBanner';
import { useIdlePreload } from './useIdlePreload';
import { usePaneResize, usePaneWidth } from '@/ui/paneWidths';
import { STICKY_MATERIAL } from '@/ui/usePhoneSticky';

/** The palette is a chunk of its own, fetched at idle after the first screen (useIdlePreload) and on the first Cmd+K at the latest. */
const CommandPalette = paletteChunk.Component;

/** What the side panel says before a page fills it. */
const SIDE_PANEL_EMPTY = 'Open an event, a person or a message to see its details here.';

/** Below this window width the calendar's pane floats while the side panel shows an event. 1440 keeps the people and calendars beside the week when an event opens (the bar's labels fit from 690 px). */
const WIDE_CALENDAR = 1400;

/** Frameer's pane state over Harbour's UI store (collapsed, the floating pane, hover opening). */
function useHarbourPane(sectionId: string) {
  // The calendar's week needs the room: on a window under 1400 px, while the side panel shows an event, the section pane floats instead of docking, so seven columns keep their width.
  const narrow = useMediaQuery(`(max-width: ${WIDE_CALENDAR - 1}px)`);
  const panelFilled = useStageStore((st) => st.panelTitle !== null);
  const panelOpen = useNavigationStore((st) => st.sidePanelOpen);
  const makeRoom = sectionId === 'calendar' && narrow && panelFilled && panelOpen;
  return usePaneFromStore(useUIStore, { collapsed: 'paneCollapsed', open: 'compactPaneOpen', setOpen: 'setCompactPaneOpen', toggleCollapsed: 'togglePane', toggleOpen: 'toggleCompactPane', openOnHover: 'openPaneOnHover', closeOnLeave: 'closePaneOnLeave' }, { forceFloating: makeRoom });
}

/** Ctrl or Cmd + backslash collapses or restores the docked pane, and opens or closes the floating one. It is the one chord the shell handles outside the keymap (it works from a field too). */
function usePaneShortcut(toggle: () => void) {
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key === '\\') {
        event.preventDefault();
        toggle();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [toggle]);
}

/** The global keys: `?` opens the shortcuts sheet and `g` plus a letter jumps to a section. There are no keys on a phone. */
function useGlobalKeys(go: (href: string) => void, isMobile: boolean) {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (isMobile) return;
    const offs = [
      shortcuts.register('help', () => setOpen(true)),
      ...GO_TARGETS.map((t) =>
        shortcuts.register(`go.${t.key}`, () => {
          setOpen(false);
          go(t.href);
        }),
      ),
    ];
    return () => offs.forEach((off) => off());
  }, [go, isMobile]);
  shortcuts.useListener({ enabled: !isMobile });
  return { open, close: useCallback(() => setOpen(false), []) };
}

/** The page in the stage. A page that throws shows a calm retry (with the section's picture) instead of a blank stage; moving to another page tries again (a thread of a mail list is not another page: stageKey). */
function StageContent() {
  const { pathname } = useLocation();
  // A page that failed under a key shared by its threads is tried again when the path changes, as a new key would have.
  const boundary = useRef<ErrorBoundary>(null);
  useEffect(() => boundary.current?.handleReset(), [pathname]);
  return (
    <ErrorBoundary ref={boundary} key={stageKey(pathname)} context="Stage" picture={<SectionPicture section="settings" size={120} />}>
      <Outlet />
    </ErrorBoundary>
  );
}

/** The stage, named by the page's title (`stage-title`), or by the section's name where the page has none (a section's landing page while the pane docks and names the section in its heading row). On a phone the header and the large title sit above the content; on desktop the docked bar sits over the stage's card, so the content starts below it and scrolls under it. */
/**
 * The phone's header floats over the stage (it is translucent chrome, content passes under it), so the stage's scroller runs the full height and pads its top by the header as it stands at rest: the header row and the large title. The largest height seen for a page is kept, so the title collapsing while the list scrolls does not move the content. `--phone-bar` is the header row alone (what sticky parts sit under), `--phone-top` the whole at rest and `--phone-bottom` clears the floating tab bar (22 px gap + 66 px bar + 16 px air + the safe area).
 */
function usePhoneInsets(mobile: boolean, key: string): { ref: React.RefObject<HTMLDivElement | null>; style: CSSProperties } {
  const ref = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ key, bar: 60, top: 60 });
  useEffect(() => {
    const el = ref.current;
    if (!mobile || !el || typeof ResizeObserver === 'undefined') return;
    const read = () => {
      const top = Math.ceil(el.getBoundingClientRect().height);
      const bar = Math.ceil(el.querySelector('header')?.getBoundingClientRect().height ?? top);
      setSize((was) => (was.key === key ? { key, bar: Math.max(was.bar, bar), top: Math.max(was.top, top) } : { key, bar, top }));
    };
    read();
    const seen = new ResizeObserver(read);
    seen.observe(el);
    return () => seen.disconnect();
  }, [mobile, key]);
  const style = { '--phone-bar': `${size.bar}px`, '--phone-top': `${size.top + 6}px`, '--phone-bottom': 'calc(104px + env(safe-area-inset-bottom, 0px))' } as CSSProperties;
  return { ref, style };
}

/** The edge material (it switches on at once, with no fade-in: rows slide under the header's chips from the first pixel): on a phone, once the content has scrolled under the header, the band under the header row (the chips or period header, and what sticks under them: `--phone-sticky` and `--phone-under`) takes the header's own material, the bar's translucent paper and its blur, with a crisp hairline at its foot, so the header row and the band read as one surface that rows pass under softly (`--edge-on` is 1 from the first pixel of scroll); and the foot has a fade in the page's colour (the canvas) so rows dissolve before the floating tab bar. Neither takes a press. */
function useEdgeOn(mobile: boolean, key: string): React.RefObject<HTMLElement | null> {
  const ref = useRef<HTMLElement>(null);
  useEffect(() => {
    const main = ref.current;
    if (!mobile || !main) return;
    const apply = (top: number) => {
      main.style.setProperty('--edge-on', top > 0 ? '1' : '0');
    };
    // A page can keep another page's scroller under it (the phone's mail list under an open thread: hidden, inert, scroll kept), so the material starts from the scroller that shows.
    const shown = Array.from(main.querySelectorAll<HTMLElement>('[data-own-scroll]')).find((el) => !el.closest('[inert]'));
    apply(shown?.scrollTop ?? 0);
    const onScroll = (event: Event) => {
      if (!(event.target instanceof HTMLElement) || event.target.closest('[inert]')) return;
      apply(event.target.scrollTop);
    };
    main.addEventListener('scroll', onScroll, { capture: true, passive: true });
    return () => main.removeEventListener('scroll', onScroll, { capture: true });
  }, [mobile, key]);
  return ref;
}

function Stage({ children, mobile, label, onBrowse, browseLabel }: { children: ReactNode; mobile: boolean; label: string; onBrowse?: () => void; browseLabel?: string }) {
  const banner = useServerBannerVisible(mobile);
  const { pathname } = useLocation();
  // The header's title follows the page a beat later (the crumb is set by the page's own effect), so the insets start over for the crumb too: a read of the old, taller header must not stay as the largest seen (Back from a thread left a 41 px empty band).
  const crumb = useStageStore((st) => st.crumb);
  const { ref: topRef, style: insetStyle } = usePhoneInsets(mobile, `${pathname}|${crumb ?? ''}`);
  const main = useEdgeOn(mobile, pathname);
  // The banner takes its own space under the docked bar, so the scroll area below it needs no inset of its own.
  const inset = mobile ? 'pt-[var(--phone-top)] pb-[var(--phone-bottom)] has-[[data-own-scroll]]:p-0' : banner ? '' : 'pt-[var(--bar-height)] [scroll-padding-top:var(--bar-height)]';
  return (
    <main ref={main} id="main" tabIndex={-1} aria-labelledby="stage-title" aria-label={label} className={`${mobile ? 'paper-surface ' : ''}relative flex min-h-0 min-w-0 flex-1 flex-col outline-none`} style={mobile ? insetStyle : undefined}>
      {mobile ? (
        <>
          <div aria-hidden="true" data-testid="phone-edge-top" className={`pointer-events-none absolute inset-x-0 z-10 border-b border-[var(--line)] opacity-[var(--edge-on,0)] ${STICKY_MATERIAL}`} style={{ top: 'var(--phone-bar)', height: 'calc(var(--phone-sticky, 0px) + var(--phone-under, 8px))' }} />
          <div aria-hidden="true" data-testid="phone-edge-bottom" className="pointer-events-none absolute inset-x-0 bottom-0 z-10" style={{ height: 'calc(112px + env(safe-area-inset-bottom, 0px))', background: 'linear-gradient(to top, var(--canvas) calc(50px + env(safe-area-inset-bottom, 0px)), transparent)' }} />
        </>
      ) : null}
      {mobile ? (
        <div ref={topRef} data-testid="phone-top" className="phone-top pointer-events-none absolute inset-x-0 top-0 z-20 [&_a]:pointer-events-auto [&_button]:pointer-events-auto [&_[role=toolbar]]:pointer-events-auto">
          <HarbourPhoneHeader onBrowse={onBrowse} browseLabel={browseLabel} />
        </div>
      ) : null}
      {banner ? (
        <div className={mobile ? 'pt-[var(--phone-bar)]' : 'pt-[var(--bar-height)]'}>
          <ServerBanner />
        </div>
      ) : null}
      <div data-stage-scroll={mobile ? '' : undefined} className={`min-h-0 flex-1 overflow-y-auto ${inset}`}>{children}</div>
    </main>
  );
}

/** Presses that do not close the floating panel: the menus, pickers and lists its fields open (drawn outside it), a dialog, the toast, and the bar's own toggle (which closes it itself). */
const PANEL_IGNORE = "[data-floating-panel], [role='listbox'], [role='menu'], [role='dialog']:not([data-testid$='-overlay']), [data-testid='toast'], button[aria-label$='side panel']";

export function AppShell() {
  const isMobile = useIsMobile();
  usePaper();
  useIdlePreload();
  const router = useRouter();
  const keys = useGlobalKeys(
    useCallback((href: string) => router.history.push(href), [router]),
    isMobile,
  );
  const [paletteOpen, setPaletteOpen] = useState(false);
  const closePalette = useCallback(() => setPaletteOpen(false), []);
  useShortcut(
    'palette',
    useCallback(() => setPaletteOpen(true), []),
  );
  const sheet = (
    <>
      {keys.open ? <ShortcutsSheet rows={SHORTCUT_ROWS} onClose={keys.close} /> : null}
      {paletteOpen ? (
        <Suspense fallback={null}>
          <CommandPalette onClose={closePalette} />
        </Suspense>
      ) : null}
    </>
  );
  const { pathname } = useLocation();
  const sectionId = sectionOfPath(pathname);
  const section = getSection(sectionId);
  const pane = useHarbourPane(sectionId);
  // One pane width for every section, kept on this device once dragged.
  const paneWidth = usePaneWidth('pane') ?? undefined;
  const paneResize = usePaneResize('pane', 'Pane width');
  const panelWidth = usePaneWidth('panel') ?? undefined;
  const panelResize = usePaneResize('panel', 'Side panel width');
  usePaneShortcut(pane.toggle);
  const drawerOpen = useUIStore((s) => s.drawerOpen);
  const setDrawerOpen = useUIStore((s) => s.setDrawerOpen);

  // The household and its people load once the person is in, and follow the realtime topic until sign-out.
  useEffect(() => {
    void useHouseholdStore.getState().start();
  }, []);
  useEffect(() => trackConnectivity(), []);
  // The queue of writes, the open windows and the realtime topics run while the app is open.
  useSyncEngine();

  const skipLink = (
    <a href="#main" className="sr-only z-[400] rounded-full bg-[var(--paper)] px-4 py-2 text-sm text-[var(--ink)] focus:not-sr-only focus:fixed focus:left-4 focus:top-4">
      Skip to content
    </a>
  );

  const sidePanelOpen = useNavigationStore((s) => s.sidePanelOpen);
  const setSidePanelOpen = useNavigationStore((s) => s.setSidePanelOpen);
  // On a phone the sheet's own header names what fills it ("Event") with the one close button; the second heading row only appears for a Back arrow.
  const panelTitle = useStageStore((st) => st.panelTitle);
  const panelBack = useStageStore((st) => st.panelBack);
  const sidePanel = <SidePanel slide ignore={PANEL_IGNORE} open={sidePanelOpen} label={isMobile && panelTitle ? panelTitle : undefined} heading={isMobile && !panelBack ? <span className="sr-only">{panelTitle}</span> : undefined} overlayBelow={PANEL_FLOATS_BELOW} onClose={() => setSidePanelOpen(false)} enabled={hasSidePanel(pathname)} empty={SIDE_PANEL_EMPTY} width={panelWidth} resize={panelResize} />;

  if (isMobile) {
    return (
      <StageToolsProvider>
        {skipLink}
        <div className="flex h-dvh flex-col bg-[var(--canvas)]">
          <Stage mobile label={section.label} onBrowse={() => setDrawerOpen(true)} browseLabel={`Browse ${section.label}`}>
            <StageContent />
          </Stage>
          <HarbourPhoneTabs activeSection={sectionId} />
          <MobileDrawer isOpen={drawerOpen} onClose={() => setDrawerOpen(false)} title={section.label} closeIcon={<ChromeIcon name="close" className="h-5 w-5" />}>
            {/* Following a link in the pane closes the drawer. */}
            <div onClick={(event) => (event.target as HTMLElement).closest('a') && setDrawerOpen(false)}>
              <SectionPane section={sectionId} />
            </div>
          </MobileDrawer>
        </div>
        {sidePanel}
        <NavigationBlocker />
        {sheet}
      </StageToolsProvider>
    );
  }

  return (
    <StageToolsProvider>
      {skipLink}
      <AppFrame rail={<HarbourRail activeSection={sectionId} hover={pane.hover} onSearch={() => setPaletteOpen(true)} />} pane={<SectionPane section={sectionId} />} paneHeading={<SectionPaneHeading section={sectionId} status={pane.docked ? <SyncStatus /> : undefined} />} paneState={pane} paneLabel={section.label} paneWidth={paneWidth} paneResize={paneResize}>
        <Stage mobile={false} label={section.label}>
          <StageContent />
        </Stage>
        {sidePanel}
        <StageBar paneDocked={pane.docked} />
      </AppFrame>
      <NavigationBlocker />
      {sheet}
    </StageToolsProvider>
  );
}
