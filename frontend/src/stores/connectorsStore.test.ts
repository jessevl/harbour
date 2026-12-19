/**
 * @file connectorsStore.test.ts
 * @description The connectors store without a server: a device code flow is followed until it is done (and the connector list is read again), an expired flow ends the follow, cancelling stops a pending flow at the server, and the buoy's errors come from the server's source list (the words are the server's; a source that works clears them).
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Flow, Source } from '@/api/connectorsTypes';
import { useConnectorsStore } from './connectorsStore';
import { refreshSources } from './sourcesStore';
import { useSyncStore } from './syncStore';

const api = vi.hoisted(() => ({
  listConnectors: vi.fn(),
  getApps: vi.fn(),
  putApps: vi.fn(),
  startMicrosoft: vi.fn(),
  startGoogle: vi.fn(),
  getFlow: vi.fn(),
  stopFlow: vi.fn(),
  connectFeed: vi.fn(),
  connectWithPassword: vi.fn(),
  patchConnector: vi.fn(),
  syncConnector: vi.fn(),
  moveConnector: vi.fn(),
  disconnectConnector: vi.fn(),
  getSources: vi.fn(),
  subscribeConnectors: vi.fn(() => () => undefined),
  subscribeSources: vi.fn(() => () => undefined),
  subscribeFlow: vi.fn(() => () => undefined),
}));
vi.mock('@/api/connectorsApi', () => api);
vi.mock('@/api/calendarApi', () => ({ responseStatus: (error: unknown) => (typeof error === 'object' && error !== null && 'status' in error && typeof error.status === 'number' ? error.status : null) }));

const flow = (over: Partial<Flow> = {}): Flow => ({ id: 'f1', provider: 'microsoft', state: 'pending', userCode: 'HK4P-7QM2', verificationUri: 'https://microsoft.com/devicelogin', expiresAt: '', connector: null, error: '', authorizeUrl: '', ...over });

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  api.listConnectors.mockResolvedValue([]);
  useConnectorsStore.setState({ connectors: [], apps: null, loaded: false, failed: false, forbidden: false, flow: null });
  useSyncStore.getState().setErrors([]);
});

afterEach(() => {
  vi.useRealTimers();
});

describe('following a flow', () => {
  it('reads the flow until it is done, then reads the connectors again', async () => {
    api.getFlow.mockResolvedValueOnce(flow()).mockResolvedValueOnce(flow({ state: 'done', connector: 'c1' }));
    api.getSources.mockResolvedValue([]);
    const done = useConnectorsStore.getState().follow(flow());
    await vi.advanceTimersByTimeAsync(2000);
    expect(useConnectorsStore.getState().flow?.state).toBe('pending');
    await vi.advanceTimersByTimeAsync(2000);
    const last = await done;
    expect(last.state).toBe('done');
    expect(api.getFlow).toHaveBeenCalledTimes(2);
    expect(api.listConnectors).toHaveBeenCalled();
  });

  it('ends on an expired code without reading the connectors', async () => {
    api.getFlow.mockResolvedValue(flow({ state: 'expired' }));
    const done = useConnectorsStore.getState().follow(flow());
    await vi.advanceTimersByTimeAsync(2000);
    expect((await done).state).toBe('expired');
    expect(api.listConnectors).not.toHaveBeenCalled();
  });

  it('keeps going when one read fails', async () => {
    api.getFlow.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce(flow({ state: 'denied' }));
    const done = useConnectorsStore.getState().follow(flow());
    await vi.advanceTimersByTimeAsync(4000);
    expect((await done).state).toBe('denied');
  });

  it('stops reading when told to', async () => {
    const done = useConnectorsStore.getState().follow(flow());
    useConnectorsStore.getState().unfollow();
    await vi.advanceTimersByTimeAsync(2000);
    expect((await done).state).toBe('pending');
    expect(api.getFlow).not.toHaveBeenCalled();
  });

  it('cancelling a pending flow stops it at the server and forgets it', async () => {
    api.startMicrosoft.mockResolvedValue(flow());
    await useConnectorsStore.getState().startMicrosoft({ calendar: true, contacts: 'keep', mail: false });
    expect(useConnectorsStore.getState().flow?.userCode).toBe('HK4P-7QM2');
    await useConnectorsStore.getState().cancelFlow();
    expect(api.stopFlow).toHaveBeenCalledWith('f1');
    expect(useConnectorsStore.getState().flow).toBeNull();
  });
});

describe('the connectors', () => {
  it('says forbidden when the server does (a kid)', async () => {
    api.listConnectors.mockRejectedValue({ status: 403 });
    const stop = useConnectorsStore.getState().start();
    await vi.advanceTimersByTimeAsync(0);
    expect(useConnectorsStore.getState().forbidden).toBe(true);
    stop();
  });
});

describe('sources into the buoy', () => {
  const source = (over: Partial<Source>): Source => ({ id: 's', kind: 'connector', label: 'Outlook.com', state: 'ok', words: '', since: '', action: null, ...over });

  it('puts a revoked source on the sync store in the server words, and with its id for the dot’s link, and clears it when it works again', async () => {
    api.getSources.mockResolvedValueOnce([source({ state: 'revoked', words: 'Outlook needs you to sign in again', action: 'reconnect' })]);
    await refreshSources();
    expect(useSyncStore.getState().errors).toEqual([{ source: 'Outlook.com', message: 'Outlook needs you to sign in again', action: 'reconnect', kind: 'connector', id: 's' }]);
    api.getSources.mockResolvedValueOnce([source({})]);
    await refreshSources();
    expect(useSyncStore.getState().errors).toEqual([]);
  });

  it('keeps what the buoy shows when the list cannot be read', async () => {
    useSyncStore.getState().setErrors([{ source: 'Outlook.com', message: 'x' }]);
    api.getSources.mockRejectedValue(new Error('offline'));
    await refreshSources();
    expect(useSyncStore.getState().errors).toHaveLength(1);
  });
});
