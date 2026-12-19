/**
 * @file connectorsStore.ts
 * @description The connectors the signed-in person may see (their own in full, other adults' short forms), the admin's client IDs, and the one sign-in flow that is open: Microsoft's device code is followed until it is done, expired, denied or failed (the server polls Microsoft; this only reads the flow, by its realtime topic and a short poll as a safety net, with a hard cap). Actions refresh the buoy's list when they change a state.
 * Used by: Settings › Connected accounts, Calendars and Storage.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { responseStatus } from '@/api/calendarApi';
import {
  connectFeed,
  connectWithPassword,
  disconnectConnector,
  getApps,
  getFlow,
  listConnectors,
  moveConnector,
  patchConnector,
  putApps,
  startGoogle,
  startMicrosoft,
  stopFlow,
  subscribeConnectors,
  subscribeFlow,
  syncConnector,
  type FeedInput,
  type PasswordSignIn,
} from '@/api/connectorsApi';
import type { AppSettings, AppsChange, Connector, ConnectorPatch, Flow, Purpose, Revoke } from '@/api/connectorsTypes';
import { refreshSources } from './sourcesStore';

/** The poll that backs up the realtime topic, and its cap (15 minutes of flow at one read every 2 s, plus a little). */
const FLOW_POLL_MS = 2000;
const FLOW_POLL_CAP = 480;

interface ConnectorsState {
  connectors: Connector[];
  apps: AppSettings | null;
  loaded: boolean;
  failed: boolean;
  /** The server said connectors are not for this person (a kid, a helper). */
  forbidden: boolean;
  flow: Flow | null;

  /** Loads the connectors and the apps and follows `connectors` until the returned function runs. */
  start: () => () => void;
  reload: () => Promise<void>;
  loadApps: () => Promise<void>;
  saveApps: (change: AppsChange) => Promise<void>;
  startMicrosoft: (purpose: Purpose) => Promise<Flow>;
  startGoogle: (purpose: Purpose) => Promise<Flow>;
  /** Follows an open flow to its end; resolves with the last state. */
  follow: (flow: Flow) => Promise<Flow>;
  /** Stops reading the open flow (the sign-in itself goes on at the server). */
  unfollow: () => void;
  cancelFlow: () => Promise<void>;
  signIn: (provider: 'icloud' | 'caldav', input: PasswordSignIn, purpose: Purpose) => Promise<{ connector: Connector; error: string }>;
  addFeed: (input: FeedInput) => Promise<string>;
  patch: (id: string, change: ConnectorPatch) => Promise<Connector>;
  syncNow: (id: string) => Promise<void>;
  move: (id: string, kinds: { calendar: boolean; contacts: boolean }) => Promise<void>;
  disconnect: (id: string, keep: boolean) => Promise<Revoke>;
}

let token = 0;
let flowToken = 0;

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

export const useConnectorsStore = create<ConnectorsState>()(
  devtools(
    (set, get) => {
      const reload = async () => {
        const mine = token;
        try {
          const connectors = await listConnectors();
          if (mine === token) set({ connectors, loaded: true, failed: false, forbidden: false }, false, 'loaded');
        } catch (error) {
          if (mine !== token) return;
          if (responseStatus(error) === 403) set({ connectors: [], loaded: true, forbidden: true }, false, 'forbidden');
          else set({ loaded: true, failed: get().connectors.length === 0 }, false, 'failed');
        }
      };

      const replace = (connector: Connector) => set((s) => ({ connectors: s.connectors.map((c) => (c.id === connector.id ? connector : c)) }), false, 'replace');

      /** After anything that can change a state: this list, and the buoy's. */
      const refresh = async () => {
        await reload();
        void refreshSources();
      };

      return {
        connectors: [],
        apps: null,
        loaded: false,
        failed: false,
        forbidden: false,
        flow: null,

        reload,

        start: () => {
          token += 1;
          void reload();
          void get().loadApps();
          let timer: ReturnType<typeof setTimeout> | null = null;
          const stop = subscribeConnectors(() => {
            if (timer) clearTimeout(timer);
            timer = setTimeout(() => void reload(), 250);
          });
          // A move reports progress on the connector; the topic carries it, and this read backs it up while one runs.
          const poll = setInterval(() => {
            if (get().connectors.some((c) => c.moving !== null || c.state === 'connecting')) void reload();
          }, 3000);
          return () => {
            token += 1;
            stop();
            clearInterval(poll);
            if (timer) clearTimeout(timer);
          };
        },

        loadApps: async () => {
          try {
            set({ apps: await getApps() }, false, 'apps');
          } catch {
            // Settings › Connectors says the client IDs could not be read.
          }
        },

        saveApps: async (change) => {
          set({ apps: await putApps(change) }, false, 'apps');
        },

        startMicrosoft: async (purpose) => {
          const flow = await startMicrosoft(purpose);
          set({ flow }, false, 'flow');
          return flow;
        },

        startGoogle: async (purpose) => {
          const flow = await startGoogle(purpose);
          set({ flow }, false, 'flow');
          return flow;
        },

        follow: async (first) => {
          flowToken += 1;
          const mine = flowToken;
          let flow = first;
          let wake: (() => void) | null = null;
          const stop = subscribeFlow(first.id, () => wake?.());
          try {
            for (let i = 0; i < FLOW_POLL_CAP && flow.state === 'pending' && mine === flowToken; i += 1) {
              // Wait one poll, or until the topic speaks.
              await new Promise<void>((resolve) => {
                wake = resolve;
                void sleep(FLOW_POLL_MS).then(resolve);
              });
              if (mine !== flowToken) break;
              try {
                flow = await getFlow(first.id);
              } catch {
                continue;
              }
              set({ flow }, false, 'flow');
            }
          } finally {
            stop();
          }
          if (flow.state === 'done') await refresh();
          return flow;
        },

        unfollow: () => {
          flowToken += 1;
        },

        cancelFlow: async () => {
          flowToken += 1;
          const open = get().flow;
          set({ flow: null }, false, 'flow');
          if (open && open.state === 'pending') {
            try {
              await stopFlow(open.id);
            } catch {
              // The flow ends by itself in 15 minutes.
            }
          }
        },

        signIn: async (provider, input, purpose) => {
          const answer = await connectWithPassword(provider, input, purpose);
          await refresh();
          return answer;
        },

        addFeed: async (input) => {
          const { id } = await connectFeed(input);
          await refresh();
          return id;
        },

        patch: async (id, change) => {
          const connector = await patchConnector(id, change);
          replace(connector);
          return connector;
        },

        syncNow: async (id) => {
          await syncConnector(id);
          // The check runs as a job; the state arrives on the topic, and this read shows "Checking" if it already began.
          await reload();
        },

        move: async (id, kinds) => {
          await moveConnector(id, kinds);
          await reload();
        },

        disconnect: async (id, keep) => {
          const revoke = await disconnectConnector(id, keep);
          await refresh();
          return revoke;
        },
      };
    },
    { name: 'connectors' },
  ),
);
