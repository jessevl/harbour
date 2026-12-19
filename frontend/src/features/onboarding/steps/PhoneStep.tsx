/**
 * @file PhoneStep.tsx
 * @description "Set up my phone too" at the end of onboarding (docs/guides/PHONES.md): a name and the kind of phone, then the same device password and QR code Settings › Other devices makes (NewDevicePanel, shown once). The phone reads both of the person's address books. "I have copied it" forgets the password and goes back to Done.
 * Used by: OnboardingFlow.
 */
import { useEffect, useState } from 'react';
import { Input, Select } from '@frameer/components';
import type { DevicePlatform } from '@/api/devicesTypes';
import { useDevicesStore } from '@/stores/devicesStore';
import { NewDevicePanel } from '@/ui/NewDevicePanel';
import { useRefusedField } from '@/ui/useRefusedField';
import { Ghost, Lead, Primary, Problem, StepFrame } from './StepFrame';

const PLATFORMS: Array<{ value: DevicePlatform; label: string }> = [
  { value: 'ios', label: 'iPhone or iPad' },
  { value: 'android', label: 'Android (DAVx⁵)' },
  { value: 'other', label: 'Something else' },
];

/** What a refused name means (POST /api/devices names it). */
const DEVICE_FIELDS = { name: 'Give the phone a name of up to 100 characters.' };

/** The phone this browser is on, as a first guess. */
function guessPlatform(): DevicePlatform {
  return /android/i.test(navigator.userAgent) ? 'android' : 'ios';
}

export function PhoneStep({ firstName, onBack }: { firstName: string; onBack: () => void }) {
  const created = useDevicesStore((s) => s.created);
  const [name, setName] = useState(`${firstName}’s phone`);
  const [platform, setPlatform] = useState<DevicePlatform>(guessPlatform);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const refused = useRefusedField(DEVICE_FIELDS);

  // The password is forgotten when the person leaves this screen.
  useEffect(() => () => useDevicesStore.getState().forget(), []);

  const make = async () => {
    setBusy(true);
    setError('');
    try {
      await useDevicesStore.getState().create({ name: name.trim(), platform, books: 'all' });
    } catch (cause) {
      setError(refused.fail(cause, 'Harbour could not make a password for this phone.') ?? '');
    } finally {
      setBusy(false);
    }
  };

  return (
    <StepFrame step="done" title="Set up your phone." footer={created ? undefined : <Ghost onClick={onBack}>Not now</Ghost>}>
      {created ? (
        <NewDevicePanel created={created} onDone={() => { useDevicesStore.getState().forget(); onBack(); }} />
      ) : (
        <form
          aria-label="Set up my phone"
          className="flex flex-col gap-3"
          onSubmit={(event) => {
            event.preventDefault();
            void make();
          }}
        >
          <Lead>Your phone’s own calendar and contacts can sync with Harbour. This makes a password just for that phone; you can switch it off later in Settings.</Lead>
          {error ? <Problem>{error}</Problem> : null}
          <Input {...refused.mark('name')} error={refused.said('name')} label="Phone name" value={name} onChange={(e) => setName(e.target.value)} />
          <div className="text-[13px] text-[var(--ink-2)]">
            <span id="phone-kind">What kind of phone</span>
            <div className="mt-1">
              <Select aria-labelledby="phone-kind" fullWidth value={platform} onChange={(value) => setPlatform(value as DevicePlatform)} options={PLATFORMS} />
            </div>
          </div>
          <Primary onClick={() => void make()} disabled={name.trim() === ''} busy={busy}>
            Make password
          </Primary>
        </form>
      )}
    </StepFrame>
  );
}
