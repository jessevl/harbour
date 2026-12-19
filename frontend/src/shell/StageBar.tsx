/**
 * @file StageBar.tsx
 * @description Harbour's docked bar: Frameer's `DockedBar` with the breadcrumb (`crumbsFor`, with the name a page gave it through `StageCrumb`; while the pane docks it leaves the section out, which the pane's heading row beside it names), the sync dot right after it (while the pane floats or is collapsed; while it docks the dot follows the pane heading's section name), the tools the current view registered, and the side panel toggle (only on screens where the panel does something); above an open side panel, its heading with the hide toggle, as wide as the panel (which the person may resize). The tools stay while the panel is open. Coral marks actions and selection only: no tool here sets `primary`.
 *
 * Used by: the app shell.
 */
import { useLocation } from '@tanstack/react-router';
import { ChromeIcon } from '@frameer/components/ui/ChromeIcons';
import { BarTools, DockedBar, PanelToggle, PillHeader, useStageStore, usePanelOverlay } from '@frameer/shell/parts';
import { useNavigationStore } from '@/stores/navigationStore';
import { PANEL_FLOATS_BELOW, crumbsFor, hasSidePanel } from './sections';
import { SyncStatus } from './SyncStatus';
import { usePaneWidth } from '@/ui/paneWidths';

const PANEL_ICON = <ChromeIcon name="panelRight" className="h-[18px] w-[18px]" />;

export function StageBar({ paneDocked = false }: { paneDocked?: boolean }) {
  const { pathname } = useLocation();
  const detail = useStageStore((s) => s.crumb);
  const withPanel = hasSidePanel(pathname);
  const open = useNavigationStore((s) => s.sidePanelOpen);
  const toggle = useNavigationStore((s) => s.toggleSidePanel);
  const panelOpen = open && withPanel;
  // Below the overlay width the panel floats over the stage and the bar draws no half for it, so the toggle stays in the tools (as the close button) while it is open.
  const overlaid = usePanelOverlay(PANEL_FLOATS_BELOW);
  // The panel's half is as wide as the panel the person may have resized (ui/paneWidths).
  const panelWidth = usePaneWidth('panel') ?? undefined;
  return (
    <DockedBar
      crumbs={<PillHeader bar crumbs={paneDocked ? crumbsFor(pathname, detail).slice(1) : crumbsFor(pathname, detail)} />}
      status={paneDocked ? undefined : <SyncStatus />}
      trailing={<BarTools divider={false} panelToggle={!withPanel || (panelOpen && !overlaid) ? null : <PanelToggle open={panelOpen} onToggle={toggle} icon={PANEL_ICON} />} />}
      panel={{ open: panelOpen, slide: true, width: panelWidth, overlayBelow: PANEL_FLOATS_BELOW, toggle: <PanelToggle open onToggle={toggle} icon={PANEL_ICON} /> }}
    />
  );
}
