/**
 * @file authStore.ts
 * @description The session: which screen the root layout shows (starting, setup while no household exists, signed-out, ready, or an error with a retry), who is signed in, and the sign-in, sign-out and password flows. The token is kept by the PocketBase client under `harbour-auth`; this store holds the person's record and the state of the requests.
 *
 * Used by: the root layout, the sign-in, setup and invitation screens, the account settings and the rail.
 */
import { ClientResponseError, type RecordModel } from "pocketbase";
import { create } from "zustand";
import { devtools } from "zustand/middleware";
import {
  changePassword as sendPasswordChange,
  endThisSession,
  signOutEverywhere as sendSignOutEverywhere,
  isAuthenticated,
  onAuthChange,
  onAuthError,
  pb,
  setKeepSignedIn,
} from "@/api";
import { postYardSignIn } from "@/api/suiteApi";
import { resetSuiteApps } from "@frameer/shell/parts";
import { isSessionExpired } from "@frameer/lib/errors";
import { requestErrorMessage } from "@/api/requestError";
import { askPersistentStorage } from "@/sync/persistStorage";
import { useConfigStore } from "./configStore";
import { useHouseholdStore } from "./householdStore";

export { requestErrorMessage };

/** What the device keeps belongs to the signed-in person (sync/deviceOwner.ts); it is a lazy chunk because it brings Dexie. */
const device = () => import("@/sync/deviceOwner");

/** Makes the device this person's before anything reads it; never rejects. */
const claim = (id: string): Promise<void> =>
  device()
    .then((d) => d.claimDevice(id))
    .catch(() => undefined);

/** Empties the device; never rejects. */
const release = (keepUnsent = false): Promise<void> =>
  device()
    .then((d) => d.releaseDevice(keepUnsent))
    .catch(() => undefined);

/** This browser's push subscription ends with the session (sync/browserPush.ts); a lazy chunk, with the push API. */
const push = () => import("@/sync/browserPush");

/** Unsubscribes this browser from the person's push; with `tellServer` (the session is still valid) the server forgets its row too. Never rejects. */
const dropPush = (tellServer: boolean): Promise<void> =>
  push()
    .then((p) => p.dropBrowserPush(tellServer))
    .catch(() => undefined);

/** True while this tab is the one signing out, so that following the session's end does not reload under the wipe. */
let signingOut = false;

/** True once this tab has put another person's sign-in in place of the session (an invitation), so following the session does not reload under it. */
let switching = false;

/** How many changes the signed-in person made that have not been sent; 0 when none (or the device cannot be read). */
export function unsentChanges(): Promise<number> {
  return device().then(
    (d) => d.unsentChanges(),
    () => 0,
  );
}

/** Loads the app afresh at `to`, so the stores' memory starts from nothing. Skipped where there is no page. */
function loadAfresh(to: string): void {
  if (
    typeof window !== "undefined" &&
    typeof window.location?.assign === "function"
  )
    window.location.assign(to);
}

/** A fresh page forgets what the stores held in memory: the next person starts from nothing. Skipped where there is no page (tests of plain modules). */
function reloadApp(): void {
  if (
    typeof window !== "undefined" &&
    typeof window.location?.reload === "function"
  )
    window.location.reload();
}

export type Phase = "starting" | "setup" | "signed-out" | "ready" | "error";

/** The signed-in person as the auth record describes them; the household's own entry for them (with the role) is richer once loaded. */
export interface Me {
  id: string;
  email: string;
  name: string;
  initial: string;
}

/** Reads the fields the app uses from a users record, whatever the server sent. */
export function toMe(record: RecordModel): Me {
  const name = String(record.name ?? "");
  return {
    id: record.id,
    email: String(record.email ?? ""),
    name,
    initial: String(record.initial ?? "") || name.charAt(0).toUpperCase(),
  };
}

function statusOf(error: unknown): number {
  return error instanceof ClientResponseError ? error.status : 0;
}

interface AuthState {
  phase: Phase;
  errorMessage: string | null;
  me: Me | null;
  /** True while a sign-in or password request runs. */
  isLoading: boolean;
  /** The message of the last failed request, shown in the form. */
  error: string | null;
  /** The session ended while the app was open: the prompt offers to reconnect. */
  sessionExpired: boolean;
  /** How many changes have not been sent while a sign-out waits for the person to decide; 0 when none waits. */
  unsentOnSignOut: number;

  /** Reads the server's config and the stored session and settles on a phase. */
  start: () => Promise<void>;
  /** With `keepSignedIn` false the session lasts until the tab or window closes. */
  login: (
    email: string,
    password: string,
    keepSignedIn?: boolean,
  ) => Promise<void>;
  /** Signs in with the id token Yard handed back (`keep me signed in` is on, as Yard's one tap implies). Rejects with the server's words (no access, expired link). */
  loginWithYard: (idToken: string, nonce: string) => Promise<void>;
  /** Takes the sign-in the setup or invitation call just stored and opens the app. */
  adoptSession: () => void;
  /**
   * Replaces the signed-in person's session with another's on this device (an invitation accepted where someone is
   * signed in, after the page asked): `signIn` stores the new sign-in, the device is claimed for the new person
   * (emptied, the previous person's unsent changes and push subscription with it) and the app loads afresh at `to`,
   * so nothing of the previous person stays in memory. Rejects, and changes nothing, when `signIn` fails.
   */
  switchPerson: (signIn: () => Promise<void>, to: string) => Promise<void>;
  /** Signs out. When changes were made that have not been sent, it first asks (`unsentOnSignOut`) and waits for `confirmSignOut` or `cancelSignOut`. */
  signOut: () => void;
  /** Signs out and drops the changes not sent yet. */
  confirmSignOut: () => void;
  cancelSignOut: () => void;
  /** Ends every session of this person on every device through the server, then signs out here and drops the unsent changes (they could not be sent anyway). Rejects, and stays signed in, when the server could not do it. */
  signOutEverywhere: () => Promise<void>;
  /** Ends a session that is already over (expired): the changes not sent stay on the device for the same person's next sign-in, and are sent once they have signed in; this browser's push subscription ends. */
  endExpiredSession: () => void;
  /** Changes the password through the server's account route, which answers with a fresh sign-in that replaces the session the change ended. The server removes the person's push subscriptions; this browser's is made again with its choices. */
  changePassword: (oldPassword: string, password: string) => Promise<void>;
  dismissSessionExpired: () => void;
  clearError: () => void;
}

export const useAuthStore = create<AuthState>()(
  devtools(
    (set, get) => {
      /** Runs a request that shows progress and an error message. */
      const request = async (
        name: string,
        fallback: string,
        run: () => Promise<void>,
      ): Promise<void> => {
        set({ isLoading: true, error: null }, false, `${name}/start`);
        try {
          await run();
          set({ isLoading: false }, false, `${name}/success`);
        } catch (error) {
          set(
            { error: requestErrorMessage(error, fallback), isLoading: false },
            false,
            `${name}/error`,
          );
          throw error;
        }
      };

      /**
       * Ends the session and empties the device, then reloads so that nothing of the person stays in memory. This
       * browser's push subscription ends first, while the token can still ask the server to forget it
       * (`tellServer`; not after Sign out everywhere, which removed every row, nor for a session already over).
       */
      const finish = async (
        keepUnsent: boolean,
        tellServer: boolean,
      ): Promise<void> => {
        signingOut = true;
        useHouseholdStore.getState().stop();
        resetSuiteApps();
        set(
          {
            me: null,
            phase: "signed-out",
            error: null,
            sessionExpired: false,
            unsentOnSignOut: 0,
          },
          false,
          "signOut",
        );
        // The screen has changed at once; the token is kept until the server has been asked to forget this browser's push and its session.
        await Promise.all([dropPush(tellServer), tellServer ? endThisSession() : undefined]);
        pb.authStore.clear();
        await release(keepUnsent);
        signingOut = false;
        reloadApp();
      };

      return {
        phase: "starting",
        errorMessage: null,
        me: null,
        isLoading: false,
        error: null,
        sessionExpired: false,
        unsentOnSignOut: 0,

        start: async () => {
          set({ phase: "starting", errorMessage: null }, false, "start");
          // The device's copy and the three requests run side by side: a person with a session and a kept household sees the app at once.
          const signedIn = isAuthenticated();
          const stored = pb.authStore.record;
          // What the device kept is read only once it is known to be this person's.
          const claimed =
            signedIn && stored ? claim(stored.id) : Promise.resolve();
          const kept = signedIn
            ? claimed
                .then(() =>
                  Promise.all([
                    useHouseholdStore.getState().hydrate(),
                    useConfigStore.getState().hydrate(),
                  ]),
                )
                .then(([household]) => household)
            : Promise.resolve(false);
          const configRequest = useConfigStore.getState().fetchConfig();
          // The household is asked for now, beside the config and the refresh, not after them: the shell waits for it on a device that has none kept.
          if (signedIn) {
            void useHouseholdStore.getState().start();
            // The first screen's week too, from what the device knows (its zone, its calendar view), not after the household and the calendars have answered.
            void import("@/sync/warm")
              .then((m) => m.warmFirstScreen())
              .catch(() => undefined);
          }
          const refresh = signedIn
            ? pb
                .collection("users")
                .authRefresh()
                .then(
                  (auth) => ({ auth }),
                  (error: unknown) => ({ error }),
                )
            : null;
          const record = pb.authStore.record;
          if ((await kept) && record && get().phase === "starting")
            set({ phase: "ready", me: toMe(record) }, false, "start/kept");
          const config = await configRequest;
          // A sign-in that happened while the config was on its way (the claim link's password, an invitation: `adoptSession`, `login`) is newer than the snapshot taken above, which saw no session. Falling through would put this person back at the sign-in screen until a reload.
          if (!signedIn && get().me) return;
          if (config?.needsSetup) {
            set({ phase: "setup" }, false, "start/setup");
            return;
          }
          if (!refresh) {
            // Without an answer from the server there is nothing to sign in to.
            if (config === null)
              set(
                {
                  phase: "error",
                  errorMessage:
                    "Harbour did not answer. Check that the server is running and try again.",
                },
                false,
                "start/unreachable",
              );
            else
              set({ phase: "signed-out", me: null }, false, "start/signedOut");
            return;
          }
          const result = await refresh;
          if ("auth" in result) {
            set(
              { phase: "ready", me: toMe(result.auth.record) },
              false,
              "start/ready",
            );
            // A person signed in before Harbour asked to keep its storage is asked once.
            void askPersistentStorage(false);
          } else {
            const error = result.error;
            // A rejected token, or a person who no longer exists, ends the session.
            if (
              isSessionExpired(error) ||
              statusOf(error) === 400 ||
              statusOf(error) === 404
            ) {
              signingOut = true;
              await dropPush(false);
              pb.authStore.clear();
              useHouseholdStore.getState().stop();
              // A token the server no longer takes (a password change, Sign out everywhere elsewhere) keeps the changes not sent for the same person's sign-in; a person who no longer exists keeps nothing.
              await release(isSessionExpired(error));
              signingOut = false;
              set({ phase: "signed-out", me: null }, false, "start/rejected");
              return;
            }
            // Offline: the stored record opens the app and the sync engine catches up later.
            const cached = pb.authStore.record;
            if (cached)
              set({ phase: "ready", me: toMe(cached) }, false, "start/cached");
            else
              set(
                {
                  phase: "error",
                  errorMessage:
                    "Harbour did not answer. Check that the server is running and try again.",
                },
                false,
                "start/error",
              );
          }
        },

        login: async (email, password, keepSignedIn = true) => {
          await request("login", "Sign-in failed", async () => {
            setKeepSignedIn(keepSignedIn);
            const auth = await pb
              .collection("users")
              .authWithPassword(email.trim().toLowerCase(), password);
            await claim(auth.record.id);
            set({
              me: toMe(auth.record),
              phase: "ready",
              sessionExpired: false,
            });
            // The device now holds this person's changes and copies: ask the browser to keep them.
            void askPersistentStorage(true);
          });
        },

        loginWithYard: async (idToken, nonce) => {
          await request("loginWithYard", "Sign-in with Yard failed", async () => {
            setKeepSignedIn(true);
            await postYardSignIn(idToken, nonce);
            const record = pb.authStore.record;
            if (!record) throw new Error("The server did not sign you in");
            await claim(record.id);
            set({ me: toMe(record), phase: "ready", sessionExpired: false });
            void askPersistentStorage(true);
          });
        },

        adoptSession: () => {
          const record = pb.authStore.record;
          if (!record) return;
          void claim(record.id).then(() =>
            set(
              {
                me: toMe(record),
                phase: "ready",
                sessionExpired: false,
                error: null,
              },
              false,
              "adoptSession",
            ),
          ).then(() => askPersistentStorage(true));
        },

        switchPerson: async (signIn, to) => {
          switching = true;
          try {
            await signIn();
          } catch (error) {
            switching = false;
            throw error;
          }
          const record = pb.authStore.record;
          // The claim empties the device; the previous person's push subscription is ended here too, and waited for, because the page is about to go.
          await Promise.all([record ? claim(record.id) : undefined, dropPush(false)]);
          loadAfresh(to);
        },

        signOut: () => {
          void (async () => {
            const unsent = await unsentChanges();
            if (unsent > 0)
              set({ unsentOnSignOut: unsent }, false, "signOut/ask");
            else await finish(false, true);
          })();
        },

        confirmSignOut: () => void finish(false, true),
        cancelSignOut: () =>
          set({ unsentOnSignOut: 0 }, false, "signOut/cancel"),
        endExpiredSession: () => void finish(true, false),
        signOutEverywhere: () =>
          request(
            "signOutEverywhere",
            "Could not sign out everywhere",
            async () => {
              await sendSignOutEverywhere();
              await finish(false, false);
            },
          ),

        changePassword: (oldPassword, password) =>
          request(
            "changePassword",
            "Could not change the password",
            async () => {
              if (!get().me) throw new Error("Not signed in");
              // The server removes every push subscription of the person with their other sessions; this browser's comes back with its choices.
              const { keepBrowserPushAcross } = await push();
              await keepBrowserPushAcross(() =>
                sendPasswordChange(oldPassword, password),
              );
            },
          ),

        dismissSessionExpired: () =>
          set({ sessionExpired: false }, false, "dismissSessionExpired"),
        clearError: () => set({ error: null }, false, "clearError"),
      };
    },
    { name: "AuthStore" },
  ),
);

/** Follows the client's session: signs the store out when it ends in another tab, starts afresh when another tab signed someone else in, and asks to reconnect when a request is rejected while the app is open. Returns the unsubscribe function. */
export function followSession(): () => void {
  const offChange = onAuthChange((isValid, personId) => {
    const { phase, me } = useAuthStore.getState();
    if (phase !== "ready") return;
    if (!isValid) {
      useHouseholdStore.getState().stop();
      useAuthStore.setState({ me: null, phase: "signed-out" });
      // Another tab ended the session and emptied the device: this tab's memory goes too.
      if (!signingOut) reloadApp();
    } else if (me && personId && personId !== me.id && !switching) {
      // Another tab put someone else's sign-in in place (an invitation accepted there): this tab's memory is the previous person's.
      reloadApp();
    }
  });
  const offError = onAuthError(() => {
    if (useAuthStore.getState().phase === "ready")
      useAuthStore.setState({ sessionExpired: true });
  });
  return () => {
    offChange();
    offError();
  };
}
