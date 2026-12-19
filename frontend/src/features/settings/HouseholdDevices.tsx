/**
 * @file HouseholdDevices.tsx
 * @description The household's device passwords on Settings › Phones and apps, for admins: every live device password in the household as a row (its name, whose it is, the platform and when it was last used) with Revoke, which asks first. The list and the revoke are the devices API's (GET /api/household/devices, DELETE /api/devices/{id}); a person's own passwords are made and renamed in their own group above.
 * Used by: DevicesSettings (admins only).
 */
import { useEffect } from 'react';
import { toastError, toastSuccess } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import type { HouseholdDevice } from '@/api/devicesTypes';
import { deviceUseLine, platformLabel } from '@/lib/securityWords';
import { requestErrorMessage } from '@/stores/authStore';
import { useDevicesStore } from '@/stores/devicesStore';
import { selectPerson, useHouseholdStore } from '@/stores/householdStore';
import { Group, Row } from '@frameer/settings';
import { ROW_BUTTON } from '@frameer/settings';

export function HouseholdDevices() {
  const { household: devices, loaded } = useDevicesStore();
  const household = useHouseholdStore((s) => s.household);

  useEffect(() => {
    void useDevicesStore.getState().load(true);
  }, []);

  const revoke = (device: HouseholdDevice, owner: string) =>
    useConfirmStore.getState().requestConfirm({
      title: `Revoke ${device.name}?`,
      message: `${owner}’s ${platformLabel(device.platform)} stops syncing at once. Connecting it again needs a new device password.`,
      confirmLabel: 'Revoke',
      variant: 'danger',
      onConfirm: () => {
        useDevicesStore
          .getState()
          .revoke(device.id)
          .then(() => toastSuccess('Device switched off'))
          .catch((cause: unknown) => toastError(requestErrorMessage(cause, 'Could not revoke the device')));
      },
    });

  return (
    <Group title="Everyone’s devices" label="Device passwords in the household" testId="household-devices">
      {loaded && devices.length === 0 ? <Row line="smartphone" label="No device passwords yet" /> : null}
      {devices.map((d) => {
        const owner = selectPerson(household, d.user)?.name ?? 'Someone who left';
        return (
          <Row
            key={d.id}
            testId="household-device-row"
            line={d.platform === 'thunderbird' || d.platform === 'macos' ? 'monitor' : 'smartphone'}
            label={d.name}
            hint={`${owner} · ${platformLabel(d.platform)} · ${deviceUseLine(d.lastSeenAt)}`}
            control={
              <button type="button" className={ROW_BUTTON} aria-label={`Revoke ${d.name} of ${owner}`} onClick={() => revoke(d, owner)}>
                Revoke
              </button>
            }
          />
        );
      })}
    </Group>
  );
}
