/**
 * @file suiteApi.test.ts
 * @description The suite apps call goes to GET /api/suite/apps through the PocketBase client and hands the answer on untouched.
 */
import { describe, expect, it, vi } from 'vitest';

const send = vi.hoisted(() => vi.fn(() => Promise.resolve({ apps: [{ id: 'drift', name: 'Drift', url: 'https://drift.home' }] })));
vi.mock('./client', () => ({ pb: { send } }));

import { loadSuiteApps } from './suiteApi';

describe('loadSuiteApps', () => {
  it('asks /api/suite/apps and returns the answer', async () => {
    await expect(loadSuiteApps()).resolves.toEqual({ apps: [{ id: 'drift', name: 'Drift', url: 'https://drift.home' }] });
    expect(send).toHaveBeenCalledWith('/api/suite/apps', { method: 'GET' });
  });
});
