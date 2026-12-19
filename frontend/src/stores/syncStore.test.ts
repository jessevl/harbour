/**
 * @file syncStore.test.ts
 * @description Tests how the sync flags become one display state, the dot's pose and the words: offline beats an error, an error beats syncing, and waiting changes are said in numbers.
 */
import { describe, expect, it } from 'vitest';
import { dotStateOf, computeSyncDisplayState, syncLabel } from './syncStore';

const base = { isOnline: true, isSyncing: false, pendingCount: 0, errors: [] };

describe('computeSyncDisplayState', () => {
  it('is synced when nothing is going on', () => {
    expect(computeSyncDisplayState(base)).toBe('synced');
  });

  it('puts offline before an error, an error before syncing and syncing before waiting changes', () => {
    const error = [{ source: 'Outlook', message: 'x' }];
    expect(computeSyncDisplayState({ ...base, isOnline: false, errors: error })).toBe('offline');
    expect(computeSyncDisplayState({ ...base, errors: error, isSyncing: true })).toBe('error');
    expect(computeSyncDisplayState({ ...base, isSyncing: true, pendingCount: 2 })).toBe('syncing');
    expect(computeSyncDisplayState({ ...base, pendingCount: 2 })).toBe('pending');
  });
});

describe('dotStateOf and syncLabel', () => {
  it('maps the display states onto the dot', () => {
    expect(dotStateOf('syncing')).toBe('syncing');
    expect(dotStateOf('error')).toBe('error');
    expect(dotStateOf('unreachable')).toBe('error');
    expect(dotStateOf('pending')).toBe('waiting');
    expect(dotStateOf('offline')).toBe('offline');
    expect(dotStateOf('synced')).toBe('synced');
  });

  it('names the source that failed', () => {
    expect(syncLabel('error', 0, [{ source: 'Outlook', message: '' }])).toBe('Outlook not reachable');
    expect(syncLabel('pending', 1, [])).toBe('1 change waiting to sync');
    expect(syncLabel('pending', 3, [])).toBe('3 changes waiting to sync');
  });
});

describe('a server that does not answer', () => {
  it('is unreachable while the network is up, and a dropped network stays offline', () => {
    expect(computeSyncDisplayState({ ...base, backendDown: true })).toBe('unreachable');
    expect(computeSyncDisplayState({ ...base, backendDown: true, errors: [{ source: 'Outlook', message: 'x' }] })).toBe('unreachable');
    expect(computeSyncDisplayState({ ...base, isOnline: false, backendDown: true })).toBe('offline');
  });

  it('is an error and says Harbour is not reachable; offline is its own ring and says Offline', () => {
    expect(dotStateOf('unreachable')).toBe('error');
    expect(syncLabel('unreachable', 0, [])).toBe('Harbour is not reachable');
    expect(dotStateOf('offline')).toBe('offline');
    expect(syncLabel('offline', 0, [])).toMatch(/^Offline/);
  });
});
