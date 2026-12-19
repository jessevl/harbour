/**
 * @file DeviceMailCard.test.tsx
 * @description "Mail on this device": the card says how much of the cap the opened mail uses, and Empty clears it and says so.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { DeviceMailCard } from './DeviceMailCard';

const device = vi.hoisted(() => ({ deviceMailUsage: vi.fn(), emptyDeviceMail: vi.fn() }));
const toast = vi.hoisted(() => ({ toastSuccess: vi.fn() }));
vi.mock('@/sync/mail/deviceMail', () => ({ ...device, MAX_BODIES: 500, MAX_BODY_BYTES: 25 * 1024 * 1024 }));
vi.mock('@frameer/components', async () => {
  const React = await import('react');
  return {
    toastSuccess: toast.toastSuccess,
    Button: ({ children, ...rest }: { children: React.ReactNode } & React.ButtonHTMLAttributes<HTMLButtonElement>) => React.createElement('button', rest, children),
    SettingsCard: ({ children }: { children: React.ReactNode }) => React.createElement('div', null, children),
    SettingsSectionHeader: ({ title }: { title: string }) => React.createElement('h3', null, title),
  };
});

beforeEach(() => {
  vi.clearAllMocks();
  device.emptyDeviceMail.mockResolvedValue(undefined);
});

describe('DeviceMailCard', () => {
  it('shows the size against the cap, and Empty clears the device and reads the size again', async () => {
    device.deviceMailUsage.mockResolvedValueOnce({ bytes: 3 * 1024 * 1024, bodies: 12 }).mockResolvedValueOnce({ bytes: 0, bodies: 0 });
    render(<DeviceMailCard />);
    expect(await screen.findByTestId('device-mail-size')).toHaveTextContent('12 of 500 messages');
    fireEvent.click(screen.getByRole('button', { name: 'Empty' }));
    await waitFor(() => expect(device.emptyDeviceMail).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(screen.getByTestId('device-mail-size')).toHaveTextContent('0 of 500 messages'));
    expect(toast.toastSuccess).toHaveBeenCalled();
  });
});
