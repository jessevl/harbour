/**
 * @file DeviceMailCard.tsx
 * @description The "Mail on this device" row of Settings › Mail accounts: how much of the device's own cap (25 MB or 500 bodies) the opened mail uses, and Empty. The device keeps the first page of each list, the threads and the bodies that were opened, sealed, so they read with no connection. Emptying loses nothing: the provider is the truth, and mail is fetched again the next time it is opened. Writes still waiting to be sent are kept.
 * Used by: Settings › Mail accounts.
 */
import { useCallback, useEffect, useState } from 'react';
import { toastSuccess } from '@frameer/components';
import { Row } from '@frameer/settings';
import { ROW_BUTTON } from '@frameer/settings';
import { sizeLabel } from '@/lib/compose';
import { deviceMailUsage, emptyDeviceMail, MAX_BODIES, MAX_BODY_BYTES } from '@/sync/mail/deviceMail';

export function DeviceMailCard() {
  const [usage, setUsage] = useState<{ bytes: number; bodies: number } | null>(null);
  const [busy, setBusy] = useState(false);
  const load = useCallback(() => deviceMailUsage().then(setUsage), []);
  useEffect(() => {
    let live = true;
    void deviceMailUsage().then((u) => live && setUsage(u));
    return () => {
      live = false;
    };
  }, []);

  return (
    <Row
      line="download"
      label="Mail on this device"
      hint={
        <span data-testid="device-mail-size">{usage ? `${sizeLabel(usage.bytes)} of ${sizeLabel(MAX_BODY_BYTES)} · ${usage.bodies} of ${MAX_BODIES} ${usage.bodies === 1 ? 'message' : 'messages'}` : 'Reading the size…'}</span>
      }
      testId="device-mail"
      control={
        <button
          type="button"
          className={ROW_BUTTON}
          disabled={busy || usage === null}
          onClick={async () => {
            setBusy(true);
            await emptyDeviceMail();
            toastSuccess('Mail on this device is empty. It opens from your provider again.');
            await load();
            setBusy(false);
          }}
        >
          {busy ? 'Emptying…' : 'Empty'}
        </button>
      }
    />
  );
}
