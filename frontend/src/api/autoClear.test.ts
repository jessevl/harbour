import { describe, expect, it } from 'vitest';
import { pb } from './client';

describe('a 401 answer', () => {
  it('does not sign the store out: the session-expired prompt decides', async () => {
    pb.authStore.save('token', { id: 'p1', collectionId: 'c1', collectionName: 'users' });
    pb.beforeSend = (url, options) => ({
      url,
      options: { ...options, fetch: () => Promise.resolve(new Response('{"message":"no"}', { status: 401, headers: { 'Content-Type': 'application/json' } })) },
    });
    await expect(pb.send('/api/household', {})).rejects.toMatchObject({ status: 401 });
    expect(pb.authStore.token).toBe('token');
    pb.authStore.clear();
  });
});
