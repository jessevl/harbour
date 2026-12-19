/**
 * @file AppearanceSettings.tsx
 * @description Settings › Appearance: Frameer's `AppearanceSettings` (the theme as three cards with live previews, and the density, Comfortable or Compact, that retunes spacing app-wide), wired to this device's settings. Both apply at once. The mail list's rows and quick actions are on Settings › Mail list (it uses Frameer's `DensityCard` too).
 * Used by: the settings page.
 */
import { useSettingsStore } from '@/stores/settingsStore';
import { AppearanceSettings as AppearancePage } from '@frameer/settings';

export function AppearanceSettings() {
  const theme = useSettingsStore((s) => s.theme);
  const setTheme = useSettingsStore((s) => s.setTheme);
  const density = useSettingsStore((s) => s.density);
  const setDensity = useSettingsStore((s) => s.setDensity);

  return <AppearancePage theme={theme} onTheme={setTheme} density={density} onDensity={setDensity} />;
}
