/**
 * @file devicesApi.ts
 * @description The typed client of docs/api/devices.md: the caller's devices, a new device (its password comes back once, with the text of its QR code), rename, revoke, and the household's live devices for admins. With the fixtures switch on (api/fixtures/mode.ts) the same calls are answered by an in-memory list.
 * Used by: the devices store.
 */
import { pb } from './client';
import type { CreatedDevice, Device, DeviceInput, HouseholdDevice } from './devicesTypes';
import { fixtureMode } from './fixtures/mode';

async function fixtures() {
  return import('./fixtures/settingsServer');
}

export async function getDevices(): Promise<Device[]> {
  if (fixtureMode()) return (await fixtures()).listDevices();
  const data: unknown = await pb.send('/api/devices', { method: 'GET' });
  return Array.isArray(data) ? (data as Device[]) : [];
}

export async function createDevice(input: DeviceInput): Promise<CreatedDevice> {
  if (fixtureMode()) return (await fixtures()).createDevice(input);
  return (await pb.send('/api/devices', { method: 'POST', body: input })) as CreatedDevice;
}

export async function renameDevice(id: string, name: string): Promise<Device> {
  if (fixtureMode()) return (await fixtures()).renameDevice(id, name);
  return (await pb.send(`/api/devices/${encodeURIComponent(id)}`, { method: 'PATCH', body: { name } })) as Device;
}

export async function revokeDevice(id: string): Promise<void> {
  if (fixtureMode()) return (await fixtures()).revokeDevice(id);
  await pb.send(`/api/devices/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/** Admins only. */
export async function getHouseholdDevices(): Promise<HouseholdDevice[]> {
  if (fixtureMode()) return (await fixtures()).householdDevices();
  const data: unknown = await pb.send('/api/household/devices', { method: 'GET' });
  return Array.isArray(data) ? (data as HouseholdDevice[]) : [];
}
