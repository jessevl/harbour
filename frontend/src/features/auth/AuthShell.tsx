/**
 * @file AuthShell.tsx
 * @description The layout every signed-out screen sits in, as Harbour fills Frameer's `AuthShell`: the Harbour brand (AuthBrand), a status chip naming this server ("harbour.home · online · v0.0.1"), the title, subtitle and form, the footnote, and on wide screens the Harbour mark in a coral square (AuthMarkTile) with outline tiles in the household's hues floating behind it in Frameer's `AuthArt`. The layout, the chip and the art's motion are Frameer's; the words, the picture and the server's answer are Harbour's.
 *
 * Used by: LoginForm, the setup screen, the invitation and claim screens.
 */
import { useEffect, type ReactNode } from 'react';
import { AuthArt, AuthBrand, AuthMarkTile, AuthShell as FrameerAuthShell, ServerStatusChip, serverStatusLine, type AuthTile } from '@frameer/shell/parts';
import { useConfigStore } from '@/stores/configStore';

interface AuthShellProps {
  title: string;
  subtitle?: string;
  children: ReactNode;
}

const TILES: readonly AuthTile[] = [
  { hue: 'orange', x: '8%', y: '16%', size: 84, rotate: -8, delay: 0 },
  { hue: 'green', x: '70%', y: '12%', size: 70, rotate: 10, delay: 1.2 },
  { hue: 'purple', x: '74%', y: '60%', size: 92, rotate: -6, delay: 2.1 },
  { hue: 'blue', x: '6%', y: '64%', size: 66, rotate: 12, delay: 0.6 },
  { hue: 'pink', x: '36%', y: '82%', size: 58, rotate: -4, delay: 1.8 },
  { hue: 'teal', x: '66%', y: '36%', size: 52, rotate: 6, delay: 2.8 },
];

/** The chip under the brand: the server's name, whether it answered, and its version. */
function ServerStatus() {
  const config = useConfigStore((s) => s.config);
  const isLoading = useConfigStore((s) => s.isLoading);
  const error = useConfigStore((s) => s.error);
  const fetchConfig = useConfigStore((s) => s.fetchConfig);
  // Public pages (an invitation, a reset link) can be the first screen, before the session has asked the server.
  useEffect(() => {
    if (isLoading) void fetchConfig();
  }, [isLoading, fetchConfig]);
  const line = serverStatusLine({ name: config.serverName || window.location.hostname, version: config.version, loading: isLoading && !config.version, failed: error !== null });
  return <ServerStatusChip online={line.online}>{line.text}</ServerStatusChip>;
}

export function AuthShell({ title, subtitle, children }: AuthShellProps) {
  return (
    <FrameerAuthShell
      brand={<AuthBrand app="harbour" name="Harbour" />}
      status={<ServerStatus />}
      title={title}
      subtitle={subtitle}
      footnote={<>Your family&rsquo;s mail, calendar and contacts stay on this server.</>}
      art={
        <AuthArt tiles={TILES} caption="Mail, calendar and contacts for the whole household.">
          <AuthMarkTile app="harbour" />
        </AuthArt>
      }
    >
      {children}
    </FrameerAuthShell>
  );
}
