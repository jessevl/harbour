/**
 * @file DeviceCode.tsx
 * @description Microsoft's device code as Connect draws it: the code in separate boxes (read aloud as one code), Copy code, Show as QR (the sign-in address as a QR a phone reads), the address to open, and the waiting line with its spinner. The code works for 15 minutes; the server polls Microsoft, so this only shows it.
 * Used by: MicrosoftConnect.
 */
import { useState } from 'react';
import { toastError, toastSuccess } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { Flow } from '@/api/connectorsTypes';
import { QrCode } from '@/ui/QrCode';
import { Step } from './ConnectShell';
import { QUIET_BUTTON } from './buttons';

function CodeBoxes({ code }: { code: string }) {
  return (
    <div role="img" aria-label={`Code ${code.split('').join(' ')}`} data-testid="device-code" className="flex justify-center gap-1.5">
      {code.split('').map((char, index) =>
        char === '-' ? (
          <span key={index} aria-hidden="true" className="self-center text-xl text-[var(--ink-3)]">–</span>
        ) : (
          <span key={index} aria-hidden="true" className="grid h-[50px] w-[38px] place-items-center rounded-xl bg-[var(--paper-2)] font-mono text-[23px] font-semibold shadow-[inset_0_0_0_1px_var(--line-2)]">
            {char}
          </span>
        ),
      )}
    </div>
  );
}

export function DeviceCode({ flow, who }: { flow: Flow; who: string }) {
  const [qr, setQr] = useState(false);
  const address = flow.verificationUri.replace(/^https?:\/\//, '');
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(flow.userCode);
      toastSuccess('Code copied');
    } catch {
      toastError('Could not copy. Type the code instead.');
    }
  };
  return (
    <div className="flex flex-col gap-3.5" data-testid="device-flow">
      <Step n={1}>
        On your phone or laptop, open{' '}
        <a href={flow.verificationUri} target="_blank" rel="noreferrer" className="font-semibold text-[var(--ink)] underline underline-offset-2">{address}</a>
      </Step>
      <Step n={2}>Sign in as {who} and type this code</Step>
      <CodeBoxes code={flow.userCode} />
      <div className="flex justify-center gap-2">
        <button type="button" className={QUIET_BUTTON} onClick={() => void copy()}>
          <LineIcon name="copy" size={18} />
          Copy code
        </button>
        <button type="button" className={QUIET_BUTTON} aria-pressed={qr} onClick={() => setQr((on) => !on)}>
          <LineIcon name="qr" size={18} />
          Show as QR
        </button>
      </div>
      {qr ? (
        <div className="flex justify-center">
          <QrCode text={flow.verificationUri} label={`QR code for ${address}`} size={150} />
        </div>
      ) : null}
      <p role="status" className="flex items-center justify-center gap-2.5 text-[13px] text-[var(--ink-2)]">
        <span aria-hidden="true" className="inline-block h-4 w-4 animate-spin rounded-full border-2 border-[var(--line-2)] border-t-[var(--coral)] motion-reduce:animate-none" />
        Waiting for Microsoft · the code works for 15 minutes
      </p>
    </div>
  );
}
