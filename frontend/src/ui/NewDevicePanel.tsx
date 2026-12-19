/**
 * @file NewDevicePanel.tsx
 * @description What the page shows right after a device password is made, once (docs/api/devices.md): the password with a Copy button and the words "you will not see it again", the QR code drawn in the browser, and what the phone does with it by platform. An iPhone or Mac scans for the setup profile (Harbour.mobileconfig, unsigned, so iOS says "Unverified"); an Android phone opens DAVx⁵ through the davx5:// link or its QR; Thunderbird and others copy the address, user name and password. An Apple device with all books gets a companion password, explained here in words. "I have copied it" forgets the password.
 * Used by: Settings, Other devices, and onboarding's "Set up my phone too".
 */
import { useState } from 'react';
import { toastError, toastSuccess } from '@frameer/components';
import type { CreatedDevice } from '@/api/devicesTypes';
import { ChromeIcon } from '@frameer/components/ui/ChromeIcons';
import { QrCode } from '@/ui/QrCode';

const COPY = 'inline-flex h-8 items-center gap-1.5 rounded-full border border-[var(--line-2)] px-3 text-[12.5px] font-medium outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

function CopyField({ label, value, mono = true }: { label: string; value: string; mono?: boolean }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      toastSuccess(`${label} copied`);
    } catch {
      toastError('Could not copy. Select the text and press Ctrl+C.');
    }
  };
  return (
    <div className="flex items-center gap-2">
      <div className="min-w-0 flex-1">
        <p className="text-xs text-[var(--ink-2)]">{label}</p>
        <p className={`break-all text-[13px] text-[var(--ink)] ${mono ? 'font-mono' : ''}`} data-testid={`field-${label.toLowerCase().replace(/\W+/g, '-')}`}>{value}</p>
      </div>
      <button type="button" onClick={() => void copy()} aria-label={`Copy ${label.toLowerCase()}`} className={COPY}>
        {copied ? <ChromeIcon name="check" className="h-4 w-4" /> : <ChromeIcon name="copy" className="h-4 w-4" />}
        {copied ? 'Copied' : 'Copy'}
      </button>
    </div>
  );
}

export function NewDevicePanel({ created, onDone }: { created: CreatedDevice; onDone: () => void }) {
  const { device, qr } = created;
  const apple = qr.kind === 'apple-profile';
  return (
    <section aria-label={`Set up ${device.name}`} className="space-y-4 rounded-[var(--radius-card)] border border-[var(--coral-line)] bg-[var(--paper)] p-4" data-testid="new-device">
      <h3 className="text-[15px] font-semibold">Set up {device.name}</h3>
      <div className="flex gap-5 max-sm:flex-col">
        {qr.kind !== 'url' ? (
          <div className="flex flex-none flex-col items-center gap-2">
            <QrCode text={qr.text} label={`QR code to set up ${device.name}`} />
            <p className="max-w-[176px] text-center text-xs text-[var(--ink-2)]">{apple ? 'Scan with the camera.' : 'Scan with DAVx⁵.'}</p>
          </div>
        ) : null}
        <div className="min-w-0 flex-1 space-y-3">
          <CopyField label="Password" value={created.password} />
          <p role="status" className="text-[13px] font-medium text-[var(--ink)]">This is the only time you will see this password. Copy it now; Harbour keeps only a scrambled copy.</p>
          {qr.kind === 'url' ? (
            <>
              <CopyField label="Server" value={created.server} />
              <CopyField label="User name" value={created.username} />
            </>
          ) : null}
          {apple ? (
            <p className="text-[13px] leading-[1.5] text-[var(--ink-2)]">
              The camera opens Safari, which downloads <b className="font-medium text-[var(--ink)]">Harbour.mobileconfig</b>. Open Settings, tap Profile Downloaded and install it. iOS says “Unverified” because the profile is not signed; it only sets up your calendar and contacts.{' '}
              {created.profileUrl ? <a href={created.profileUrl} className="underline underline-offset-2">Open the profile on this device</a> : null}
            </p>
          ) : null}
          {qr.kind === 'davx5' ? (
            <p className="text-[13px] leading-[1.5] text-[var(--ink-2)]">
              DAVx⁵ opens with the server, your user name and this password filled in. On this phone, <a href={qr.text} className="underline underline-offset-2">open DAVx⁵ now</a>.
            </p>
          ) : null}
          {apple && device.books === 'family' ? (
            <p className="text-[13px] leading-[1.5] text-[var(--ink-2)]" data-testid="companion-note">
              An iPhone or a Mac shows only the first address book of an account. So there are two passwords: this one opens the Family book, and “{device.name} · Only mine” opens your private contacts. The profile sets up both, so you scan once.
            </p>
          ) : null}
        </div>
      </div>
      <button type="button" onClick={onDone} className="h-9 rounded-full bg-[var(--coral-strong)] px-4 text-[13.5px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
        I have copied it
      </button>
    </section>
  );
}
