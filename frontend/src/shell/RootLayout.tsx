/**
 * @file RootLayout.tsx
 * @description Decides what to show from the session, whatever the URL: a loader while starting, the setup screen while no household exists, the sign-in form when signed out (a person whose onboarding is in progress, as the server offers it to a new admin or an invited adult, goes on to /onboarding when they sign in on the start page; a sign-in on another page, after a session ran out there, stays on it), the app shell when ready (with the compose window and compose's Undo toast, which stay over every section), and a retry screen when Harbour did not answer. The invitation, answer-link and password-reset pages are public and show whatever the session is. Applies the theme on every screen. There is no router guard: the session decides.
 *
 * Used by: routes/__root.tsx.
 */
import { memo, useCallback, useEffect } from 'react';
import { Outlet, useRouter, useRouterState } from '@tanstack/react-router';
import { installToastPolicy } from '@/lib/toastPolicy';
import { Button, ConfirmModal, Spinner, ToastContainer } from '@frameer/components';
import { DropHint } from '@/lib/dnd/DropHint';
import { LoginForm } from '@/features/auth/LoginForm';
import { ComposeWindow } from '@/features/mail/ComposeWindow';
import { UndoToast } from '@/features/mail/UndoToast';
import { UnsentChangesModal } from '@/features/auth/UnsentChangesModal';
import { SessionExpiredModal } from '@/features/auth/SessionExpiredModal';
import { SetupScreen } from '@/features/onboarding/SetupScreen';
import { heldOnboarding } from '@/api/onboardingApi';
import { SectionPicture } from '@/pictures';
import { followSession, useAuthStore } from '@/stores/authStore';
import { opensAtSignIn } from '@/stores/onboardingStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { AppShell } from './AppShell';
import { PWAHost } from './pwa/PWAHost';
import { ThemeInitializer } from './ThemeInitializer';

/** Pages that work without a session: an invitation link, the setup claim link from Yard, the return from Yard's sign-in, the Yes and I can't links of an e-mailed ask, and the link in the password reset e-mail. */
const PUBLIC_PATHS = /^\/(invite\/[^/]+|claim\/[^/]+|answer\/[^/]+|suite\/callback)\/?$/;

/** The first-run flow of a new adult: a card on the canvas, without the shell. */
const ONBOARDING_PATH = /^\/onboarding\/?$/;

/** The app's start page: `/` sends the browser to the calendar. A sign-in here may go on to onboarding. */
const START_PATH = /^\/(calendar\/?)?$/;

/** The family home page: a page of its own on any laptop at home, without the shell. */
const HOME_PATH = /^\/home\/?$/;

/** A page of its own (onboarding, home, the answer page): base.css turns off page scrolling for the shell (html and body are `overflow: hidden`), so a page taller than the window needs a scroller of its own, as Frameer's AuthShell has. The pages stay `min-h-dvh` inside it. */
function PageScroller() {
  return (
    <div data-testid="page-scroll" className="h-dvh overflow-y-auto overscroll-contain">
      <Outlet />
    </div>
  );
}

installToastPolicy();

export function RootLayout() {
  return (
    <>
      <ThemeInitializer />
      <Session />
      <ToastContainer />
      <ConfirmModal showTitle />
      <DropHint />
    </>
  );
}

/** Memoised: the router draws the root route again on every step of a navigation (a dozen times for one thread opened), and without this each step drew the whole shell and the screen in it again. Session reads what it needs itself (the session, the path). */
const Session = memo(function Session() {
  const phase = useAuthStore((s) => s.phase);
  const errorMessage = useAuthStore((s) => s.errorMessage);
  const sessionExpired = useAuthStore((s) => s.sessionExpired);
  const start = useAuthStore((s) => s.start);
  const endExpiredSession = useAuthStore((s) => s.endExpiredSession);
  const unsent = useAuthStore((s) => s.unsentOnSignOut);
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const router = useRouter();

  const signedIn = useCallback(() => {
    const me = useAuthStore.getState().me;
    if (me && START_PATH.test(pathname) && opensAtSignIn(heldOnboarding(me.id))) router.history.replace('/onboarding');
  }, [pathname, router]);

  useEffect(() => {
    void start();
    return followSession();
  }, [start]);

  if (PUBLIC_PATHS.test(pathname)) return <PageScroller />;

  switch (phase) {
    case 'starting':
      return (
        <div className="flex min-h-dvh flex-col items-center justify-center gap-2 bg-[var(--canvas)]" role="status" aria-label="Loading">
          <Spinner size={28} />
          <p className="text-sm text-[var(--ink-2)]">Starting Harbour…</p>
        </div>
      );
    case 'setup':
      return <SetupScreen />;
    case 'signed-out':
      return <LoginForm onSignedIn={signedIn} />;
    case 'error':
      return (
        <main className="flex min-h-dvh flex-col items-center justify-center gap-4 bg-[var(--canvas)] p-4 text-center">
          <SectionPicture section="settings" size={120} />
          <h1 className="text-xl font-semibold text-[var(--ink)]">Harbour could not start</h1>
          <p className="max-w-md text-sm text-[var(--ink-2)]">{errorMessage}</p>
          <Button variant="primary" onClick={() => void start()}>
            Try again
          </Button>
        </main>
      );
    case 'ready':
      return (
        <>
          <Ready pathname={pathname} />
          <PWAHost />
          <SessionExpiredModal isOpen={sessionExpired} onSignIn={endExpiredSession} />
          <UnsentChangesModal count={unsent} onStay={useAuthStore.getState().cancelSignOut} onDiscard={useAuthStore.getState().confirmSignOut} />
        </>
      );
  }
});

/** The signed-in person's screen: the shell (an adult is who signs in), or a page of its own for onboarding and the home page. The shell waits for the household (unless it cannot be read, when the shell shows what it can). */
function Ready({ pathname }: { pathname: string }) {
  const household = useHouseholdStore((s) => s.household);
  const householdError = useHouseholdStore((s) => s.error);
  const me = useAuthStore((s) => s.me?.id);
  const role = household?.people.find((p) => p.id === me)?.role;

  useEffect(() => {
    void useHouseholdStore.getState().start();
  }, []);
  if (role === undefined && household === null && householdError === null) {
    return (
      <div className="flex min-h-dvh flex-col items-center justify-center gap-2 bg-[var(--canvas)]" role="status" aria-label="Loading">
        <Spinner size={28} />
      </div>
    );
  }
  // The first-run flow (/onboarding) and the home page are pages of their own: no rail, no pane.
  if (ONBOARDING_PATH.test(pathname) || HOME_PATH.test(pathname)) return <PageScroller />;
  return (
    <>
      <AppShell />
      <ComposeWindow />
      <UndoToast />
    </>
  );
}
