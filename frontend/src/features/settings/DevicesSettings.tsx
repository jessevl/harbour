/**
 * @file DevicesSettings.tsx
 * @description Settings › Phones and apps: sync Harbour with a phone's own calendar and contacts, Thunderbird or DAVx⁵. The CalDAV and CardDAV address on a row with Copy; your device passwords as rows (platform, which address books, when each was last used) that open to Rename and Revoke (Revoke asks first and says what stops; an Apple device's "Only mine" companion sits under it and follows it; revoked ones stay listed, struck through, for 30 days); New device password opens in place (a name, what it is and, for an adult, which address books), then the password and QR code show once (NewDevicePanel). Each device has its own password, so one can be switched off without touching the others. Then the Drift address, and for admins every device password in the household (HouseholdDevices).
 * Used by: the settings page.
 */
import { useEffect, useState } from 'react';
import { Input, Select, toastError, toastSuccess } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import type { Device, DeviceBooks, DevicePlatform } from '@/api/devicesTypes';
import { useConfigStore } from '@/stores/configStore';
import { requestErrorMessage } from '@/stores/authStore';
import { useDevicesStore } from '@/stores/devicesStore';
import { useMePerson } from '@/stores/mePerson';
import { NewDevicePanel } from '@/ui/NewDevicePanel';
import { Group, Note, Row } from '@frameer/settings';
import { ROW_BUTTON, SAVE_BUTTON } from '@frameer/settings';
import { useUnsavedText } from '@/ui/unsavedText';
import { useRefusedField } from '@/ui/useRefusedField';
import { DriftAddress } from './DriftAddress';
import { HouseholdDevices } from './HouseholdDevices';

/** What a refused device name means (POST and PATCH /api/devices name it). */
const DEVICE_FIELDS = { name: 'Give the device a name of up to 100 characters.' };

const PLATFORMS: Array<{ id: DevicePlatform; label: string }> = [
  { id: 'ios', label: 'iPhone or iPad' },
  { id: 'macos', label: 'Mac' },
  { id: 'android', label: 'Android (DAVx⁵)' },
  { id: 'thunderbird', label: 'Thunderbird' },
  { id: 'other', label: 'Something else' },
];
const BOOKS: Record<DeviceBooks, string> = { all: 'Both books', family: 'Family book', mine: 'Only mine' };

function lastSeen(device: Device): string {
  if (device.revokedAt) return 'Switched off';
  if (!device.lastSeenAt) return 'Not used yet';
  const at = new Date(device.lastSeenAt.replace(' ', 'T'));
  return Number.isNaN(at.getTime()) ? '' : `Last used ${at.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })}`;
}

const run = (job: Promise<void>, ok: string) => job.then(() => toastSuccess(ok)).catch((cause) => toastError(requestErrorMessage(cause, 'That did not work', { fields: DEVICE_FIELDS })));

function DeviceRow({ device }: { device: Device }) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState(device.name);
  useUnsavedText(`device-${device.id}`, name.trim() !== device.name);
  const companion = device.companion !== '';
  const hint = `${PLATFORMS.find((p) => p.id === device.platform)?.label ?? device.platform} · ${BOOKS[device.books]} · ${lastSeen(device)}`;
  const line = device.platform === 'thunderbird' || device.platform === 'macos' ? 'monitor' : 'smartphone';
  if (device.revokedAt || companion) return <Row line={companion ? 'subitem' : line} label={device.name} hint={hint} off={device.revokedAt !== ''} testId="device-row" />;
  // A revoked password cannot be switched on again, so Revoke asks first and says what stops.
  const askRevoke = () =>
    useConfirmStore.getState().requestConfirm({
      title: `Revoke ${device.name}?`,
      message: 'It stops syncing calendars and contacts at once. Connecting it again needs a new device password.',
      confirmLabel: 'Revoke',
      variant: 'danger',
      onConfirm: () => void run(useDevicesStore.getState().revoke(device.id), 'Device switched off'),
    });
  return (
    <Row line={line} label={device.name} hint={hint} open={open} onOpenChange={setOpen} testId="device-row">
      <form
        aria-label={`Rename ${device.name}`}
        className="flex items-end gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          void run(useDevicesStore.getState().rename(device.id, name.trim()), 'Renamed').then(() => setOpen(false));
        }}
      >
        <div className="min-w-0 flex-1">
          <Input label="Device name" value={name} onChange={(event) => setName(event.target.value)} />
        </div>
        <button type="submit" className={SAVE_BUTTON} disabled={name.trim() === '' || name.trim() === device.name}>
          Rename
        </button>
      </form>
      <button type="button" className={ROW_BUTTON} aria-label={`Revoke ${device.name}`} onClick={askRevoke}>
        Revoke
      </button>
    </Row>
  );
}

function NewDevice({ adult }: { adult: boolean }) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState('');
  const [platform, setPlatform] = useState<DevicePlatform>('ios');
  const [books, setBooks] = useState<DeviceBooks>('all');
  const [busy, setBusy] = useState(false);
  const refused = useRefusedField(DEVICE_FIELDS);
  useUnsavedText('new-device', name !== '');
  const make = async () => {
    setBusy(true);
    try {
      await useDevicesStore.getState().create({ name: name.trim(), platform, ...(adult ? { books } : {}) });
      setOpen(false);
      setName('');
    } catch (cause) {
      const words = refused.fail(cause, 'Could not make a device password');
      if (words) toastError(words);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Row line="plus" label="New device password" open={open} onOpenChange={setOpen}>
      <form
        aria-label="New device password"
        className="space-y-3"
        onSubmit={(event) => {
          event.preventDefault();
          void make();
        }}
      >
        <Input {...refused.mark('name')} error={refused.said('name')} label="Device name" value={name} onChange={(event) => setName(event.target.value)} placeholder="Fold phone" />
        <Select aria-label="What is it" fullWidth value={platform} onChange={(value) => setPlatform(PLATFORMS.find((p) => p.id === value)?.id ?? 'other')} options={PLATFORMS.map((p) => ({ value: p.id, label: p.label }))} />
        {adult ? (
          <Select aria-label="Which address books" fullWidth value={books} onChange={(value) => setBooks(value === 'family' || value === 'mine' ? value : 'all')} options={[{ value: 'all', label: 'Both: the Family book and Only mine' }, { value: 'family', label: 'The Family book only' }, { value: 'mine', label: 'Only mine' }]} />
        ) : null}
        <div className="flex justify-end">
          <button type="submit" disabled={busy || name.trim() === ''} className={SAVE_BUTTON}>
            {busy ? 'Making…' : 'Make password'}
          </button>
        </div>
      </form>
    </Row>
  );
}

function CopyAddress({ address }: { address: string }) {
  const copy = () =>
    navigator.clipboard.writeText(address).then(
      () => toastSuccess('Address copied'),
      () => toastError('Could not copy the address'),
    );
  return (
    <button type="button" className={ROW_BUTTON} onClick={() => void copy()} aria-label="Copy the CalDAV and CardDAV address">
      Copy
    </button>
  );
}

export function DevicesSettings() {
  const me = useMePerson();
  const { devices, loaded, error, created } = useDevicesStore();
  const davUrl = useConfigStore((state) => state.config.davUrl);
  const address = davUrl || `${window.location.origin}/dav/`;
  const adult = me?.role === 'adult';

  useEffect(() => {
    void useDevicesStore.getState().load(false);
    return () => useDevicesStore.getState().forget();
  }, []);

  return (
    <div className="space-y-6" data-testid="devices-settings">
      <Group label="Use Harbour in other apps">
        <Row line="sync" label="CalDAV and CardDAV" hint={<code className="font-mono text-[12.5px]" data-testid="dav-address">{address}</code>} control={<CopyAddress address={address} />} />
      </Group>

      {created ? <NewDevicePanel created={created} onDone={() => useDevicesStore.getState().forget()} /> : null}

      <Group title="Your devices" label="Devices" foot={devices.some((d) => d.platform === 'ios' || d.platform === 'macos') ? 'An iPhone or Mac gets two passwords: the Family book and “· Only mine”. Revoking one revokes both.' : undefined}>
        {devices.map((d) => (
          <DeviceRow key={d.id} device={d} />
        ))}
        {loaded && devices.length === 0 ? <Row line="smartphone" label="No devices yet" /> : null}
        <NewDevice adult={adult} />
      </Group>
      {error ? <Note role="alert">{error}</Note> : null}

      {adult ? (
        <Group title="Tasks">
          <DriftAddress />
        </Group>
      ) : null}

      {me?.admin && adult ? <HouseholdDevices /> : null}
    </div>
  );
}
