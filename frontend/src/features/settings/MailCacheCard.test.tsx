/**
 * @file MailCacheCard.test.tsx
 * @description Settings › Storage › Mail cache: the row says how full the cache is and Empty empties it and reads the size again; a server that will not say leaves the row out.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { MailCacheCard } from './MailCacheCard';

const api = vi.hoisted(() => ({ getCache: vi.fn(), emptyCache: vi.fn() }));
vi.mock('@/api/composeApi', () => api);
registerHarbourIcons();

beforeEach(() => {
  vi.clearAllMocks();
  api.emptyCache.mockResolvedValue(undefined);
});

describe('MailCacheCard', () => {
  it('says how full the cache is and empties it', async () => {
    api.getCache.mockResolvedValueOnce({ bytes: 2 * 1024 * 1024, cap: 512 * 1024 * 1024, messages: 31, oldestUse: '' }).mockResolvedValue({ bytes: 0, cap: 512 * 1024 * 1024, messages: 0, oldestUse: '' });
    render(<MailCacheCard />);
    expect(await screen.findByTestId('mail-cache-size')).toHaveTextContent('2.0 MB of 512.0 MB · 31 messages');
    fireEvent.click(screen.getByRole('button', { name: 'Empty' }));
    await waitFor(() => expect(api.emptyCache).toHaveBeenCalledOnce());
    await waitFor(() => expect(screen.getByTestId('mail-cache-size')).toHaveTextContent('0 messages'));
  });

  it('leaves the row out when the server will not say', async () => {
    api.getCache.mockRejectedValue(new Error('403'));
    render(<MailCacheCard />);
    await waitFor(() => expect(api.getCache).toHaveBeenCalled());
    await waitFor(() => expect(screen.queryByTestId('mail-cache')).toBeNull());
  });
});
