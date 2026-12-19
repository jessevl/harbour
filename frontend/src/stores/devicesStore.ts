/**
 * @file devicesStore.ts
 * @description The device passwords of the signed-in person and, for admins, every live device of the household. A new device's password and QR text are held here in memory only, for the one screen that shows them (`created`), and forgotten when the person says they have copied it: the server never holds the password again (docs/api/devices.md).
 * Used by: Settings › Phones and apps (your devices and, for admins, everyone’s).
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { createDevice, getDevices, getHouseholdDevices, renameDevice, revokeDevice } from '@/api/devicesApi';
import type { CreatedDevice, Device, DeviceInput, HouseholdDevice } from '@/api/devicesTypes';

interface DevicesState {
  devices: Device[];
  household: HouseholdDevice[];
  loaded: boolean;
  error: string | null;
  /** The device just made, with its password. Shown once. */
  created: CreatedDevice | null;

  load: (admin: boolean) => Promise<void>;
  create: (input: DeviceInput) => Promise<CreatedDevice>;
  rename: (id: string, name: string) => Promise<void>;
  revoke: (id: string) => Promise<void>;
  /** Forgets the password (the person has it now). */
  forget: () => void;
}

export const useDevicesStore = create<DevicesState>()(
  devtools(
    (set, get) => ({
      devices: [],
      household: [],
      loaded: false,
      error: null,
      created: null,

      load: async (admin) => {
        try {
          const [devices, household] = await Promise.all([getDevices(), admin ? getHouseholdDevices().catch(() => []) : Promise.resolve([])]);
          set({ devices, household, loaded: true, error: null }, false, 'load');
        } catch (error) {
          set({ loaded: true, error: error instanceof Error ? error.message : 'Could not load the devices' }, false, 'load/error');
        }
      },

      create: async (input) => {
        const created = await createDevice(input);
        set({ created }, false, 'create');
        set({ devices: await getDevices() }, false, 'create/list');
        return created;
      },

      rename: async (id, name) => {
        await renameDevice(id, name);
        set({ devices: await getDevices() }, false, 'rename');
      },

      revoke: async (id) => {
        await revokeDevice(id);
        // An admin revoking from the household's list (Settings, Security) sees it go there too.
        const [devices, household] = await Promise.all([getDevices(), get().household.length > 0 ? getHouseholdDevices().catch(() => get().household) : Promise.resolve(get().household)]);
        set({ devices, household }, false, 'revoke');
        if (get().created?.device.id === id) set({ created: null }, false, 'revoke/forget');
      },

      forget: () => set({ created: null }, false, 'forget'),
    }),
    { name: 'DevicesStore' },
  ),
);
