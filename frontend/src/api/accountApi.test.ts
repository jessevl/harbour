/**
 * @file accountApi.test.ts
 * @description Changing the password posts to the server's account route (the users collection has no client update rule) and stores the fresh sign-in the answer carries, so this session continues.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ send: vi.fn(), save: vi.fn() }));
vi.mock('./client', () => ({ pb: { send: mocks.send, authStore: { save: mocks.save } } }));

import { changePassword, signOutEverywhere } from './accountApi';

beforeEach(() => {
  mocks.send.mockReset();
  mocks.save.mockReset();
});

describe('changePassword', () => {
  it('posts both passwords to /api/account/password and keeps the fresh token', async () => {
    mocks.send.mockResolvedValue({ token: 'fresh', record: { id: 'u1', collectionId: 'c', collectionName: 'users' } });
    await changePassword('old password 1', 'new password 22');
    expect(mocks.send).toHaveBeenCalledWith('/api/account/password', { method: 'POST', body: { oldPassword: 'old password 1', password: 'new password 22' } });
    expect(mocks.save).toHaveBeenCalledWith('fresh', expect.objectContaining({ id: 'u1' }));
  });

  it('lets the server error through and stores nothing', async () => {
    mocks.send.mockRejectedValue(new Error('400'));
    await expect(changePassword('wrong', 'new password 22')).rejects.toThrow('400');
    expect(mocks.save).not.toHaveBeenCalled();
  });
});

describe('signOutEverywhere', () => {
  it('posts to the server route and lets a failure through', async () => {
    mocks.send.mockResolvedValue(undefined);
    await signOutEverywhere();
    expect(mocks.send).toHaveBeenCalledWith('/api/account/sign-out-everywhere', { method: 'POST' });
    mocks.send.mockRejectedValue(new Error('500'));
    await expect(signOutEverywhere()).rejects.toThrow('500');
  });
});
