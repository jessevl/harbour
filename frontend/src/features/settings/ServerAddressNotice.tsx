/**
 * @file ServerAddressNotice.tsx
 * @description A quiet line for admins on Settings › People when the server address (HARBOUR_PUBLIC_URL, from /api/config) is unset, malformed or not the address this browser uses (lib/serverAddress). Nothing shows when it matches. The server logs the same at start.
 * Used by: PeopleSettings (admins only).
 */
import { serverAddressProblem } from '@/lib/serverAddress';
import { useConfigStore } from '@/stores/configStore';

export function ServerAddressNotice() {
  const publicUrl = useConfigStore((state) => state.config.publicUrl);
  const loading = useConfigStore((state) => state.isLoading);
  const problem = loading ? null : serverAddressProblem(publicUrl, window.location.origin);
  if (problem === null) return null;
  return (
    <p className="rounded-[var(--radius-list)] bg-[var(--paper-2)] px-3.5 py-3 text-[13px] leading-[1.5] text-[var(--ink-2)]" data-testid="server-address-notice">
      {problem}
    </p>
  );
}
