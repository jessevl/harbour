/**
 * @file SettingsRoute.tsx
 * @description The bodies of the Settings routes. `/settings` opens the first page on a wide screen; on a phone it is the list of pages: a search box, then the groups as rows with neutral icon tiles, or the matching settings while a search is typed, ending with the suite apps list, the phone's app switcher (the phone has no rail); each page opens from there with the header's back button. `/settings/$section` is the page, a lazy chunk: an address that moved leads to its new page, an unknown page says so, and a page the person may not see (Storage and Backups for admins, Week and holidays and the Care plan for adults) says who it is for. Settings › Care plan is the care feature's page, lazy-loaded here and handed to the Settings page.
 *
 * Used by: the route files `settings.index.tsx` and `settings.$section.tsx`.
 */
import { lazy, Suspense } from 'react';
import { Navigate } from '@tanstack/react-router';
import { SuiteAppsList, useSuiteApps } from '@frameer/shell/parts';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { loadSuiteApps } from '@/api/suiteApi';
import { SETTING_ENTRIES } from '@/lib/settingsSearch';
import { FIRST_SECTION, SETTINGS_LABELS, SETTINGS_MOVED, isSettingsSection, sectionVisible, settingsHref, settingsSection, visibleGroups } from '@/lib/settingsSections';
import { useSettingsViewer } from '@/stores/mePerson';
import { useHouseholdStore } from '@/stores/householdStore';
import { SectionEmpty } from '@/ui/SectionEmpty';
import { PhoneSettingsList } from '@frameer/settings/nav';

const SettingsPage = lazy(() => import('@/features/settings/SettingsPage').then((m) => ({ default: m.SettingsPage })));
/** Settings › Care plan is the care feature's page, handed to the Settings page from here, since one feature never imports another. */
const CarePlan = lazy(() => import('@/features/care/PlanPage').then((m) => ({ default: m.PlanPage })));

/** The phone's list of pages, or of the settings matching what is typed: Frameer's settings kit. */
function PhoneSettings() {
  return <PhoneSettingsList groups={visibleGroups(useSettingsViewer())} entries={SETTING_ENTRIES} labels={SETTINGS_LABELS} href={settingsHref} />;
}

export function SettingsHomeView() {
  const isMobile = useIsMobile();
  const apps = useSuiteApps(loadSuiteApps);
  if (!isMobile) return <Navigate to="/settings/$section" params={{ section: FIRST_SECTION }} replace />;
  return (
    <div className="flex flex-col gap-0.5 px-3 pb-28 pt-2 [--icon-bg:var(--paper)]">
      <PhoneSettings />
      <SuiteAppsList current="harbour" apps={apps} />
    </div>
  );
}

export function SettingsSectionView({ section }: { section: string }) {
  const viewer = useSettingsViewer();
  const household = useHouseholdStore((s) => s.household);
  const moved = SETTINGS_MOVED[section];
  if (moved) return <Navigate to="/settings/$section" params={{ section: moved }} replace />;
  if (!isSettingsSection(section)) {
    return (
      <SectionEmpty section="settings" title="Not found" testId="settings-not-found">
        There is no settings page called &ldquo;{section}&rdquo;.
      </SectionEmpty>
    );
  }
  const def = settingsSection(section);
  // A page for some waits for the household to say who is looking, then says who it is for.
  if (def.only && !household) return null;
  if (!sectionVisible(def, viewer)) {
    return (
      <SectionEmpty section="settings" title={def.label} testId="settings-not-yours">
        {def.only === 'admins' ? 'For the household’s admins.' : 'For the household’s adults.'}
      </SectionEmpty>
    );
  }
  return (
    <Suspense fallback={null}>
      <SettingsPage section={section}>{section === 'care-plan' ? <CarePlan /> : undefined}</SettingsPage>
    </Suspense>
  );
}
