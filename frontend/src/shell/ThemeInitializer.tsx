/**
 * @file ThemeInitializer.tsx
 * @description Applies the theme preference (follow the system, light or dark) and the density to the page. Frameer's ThemeInitializer does the theme; this adapter supplies the preference from the settings store.
 *
 * Used by: the root layout.
 */
import { useEffect } from 'react';
import { ThemeInitializer as FrameerThemeInitializer } from '@frameer/components';
import { useSettingsStore } from '@/stores/settingsStore';

export function ThemeInitializer() {
  const theme = useSettingsStore((s) => s.theme);
  const density = useSettingsStore((s) => s.density);
  // A root attribute lets styles/density.css retune every spacing token at once; Comfortable is the unmarked default.
  useEffect(() => {
    document.documentElement.dataset.density = density;
  }, [density]);
  return <FrameerThemeInitializer theme={theme} />;
}
