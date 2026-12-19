/**
 * @file HarbourAccount.tsx
 * @description Harbour's account button, the one of every suite app: Frameer's `RailAccount` filled with the signed-in person (avatar on their hue, name, e-mail), the theme override, Your account (Settings), and under Yard "Signed in with Yard" and the Yard account link. `HarbourAccount` sits at the rail's foot on a laptop; with `sheet` the same menu is a bottom sheet from the phone header.
 * Why here: Harbour's own account button (AccountButton) is gone; the menu and its look are Frameer's.
 * Used by: HarbourRail, HarbourPhoneHeader.
 */
import { useNavigate } from '@tanstack/react-router';
import { RailAccount } from '@frameer/shell/parts';
import { useAuthStore } from '@/stores/authStore';
import { useMePerson } from '@/stores/mePerson';
import { useSettingsStore } from '@/stores/settingsStore';
import { useSuiteInfo } from '@/stores/suiteStore';

export function HarbourAccount({ sheet }: { sheet?: boolean }) {
  const person = useMePerson();
  const theme = useSettingsStore((s) => s.theme);
  const setTheme = useSettingsStore((s) => s.setTheme);
  const signOut = useAuthStore((s) => s.signOut);
  const suite = useSuiteInfo();
  const navigate = useNavigate();
  if (!person) return null;
  return (
    <RailAccount
      person={{ name: person.name, email: person.email || undefined, hue: person.hue, initials: person.initial || undefined }}
      theme={theme}
      onTheme={setTheme}
      onYourAccount={() => void navigate({ to: '/settings/$section', params: { section: 'account' } })}
      onSignOut={signOut}
      managed={suite.managed}
      yardAccountHref={suite.managed ? `${suite.yardUrl}/account` : undefined}
      sheet={sheet}
    />
  );
}
