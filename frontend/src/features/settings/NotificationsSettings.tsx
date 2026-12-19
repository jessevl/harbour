/**
 * @file NotificationsSettings.tsx
 * @description Settings › Notifications: this device first, as a switch on a row (on: permission, then the subscription; off: the subscription goes); while it is on, a switch per kind (care questions and check-ins; for adults new mail, with "Show sender and subject" and, with more accounts, which ones; event reminders, for a phone whose own calendar has no Harbour). Then the person's other devices, each with Remove. Where the browser cannot receive push, one line says why: blocked in the browser, an iPhone that has to install Harbour first, or no support.
 * Used by: the settings page.
 */
import { useEffect, useMemo, useState } from 'react';
import { toastError } from '@frameer/components';
import type { PushChange, PushKind, PushSubscriptionInfo } from '@/api/pushApi';
import { listAccounts } from '@/api/mailApi';
import type { MailAccount } from '@/api/mailTypes';
import { pushSupport, readPushEnv, toggleAccount, type PushSupport } from '@/lib/pushSupport';
import { selectThisDevice, usePushStore } from '@/stores/pushStore';
import { useMePerson } from '@/stores/mePerson';
import { Group, Note, Row, Switch } from '@frameer/settings';
import { ROW_BUTTON } from '@frameer/settings';

function Blocked({ support }: { support: Exclude<PushSupport, 'supported'> }) {
  const text: Record<typeof support, string> = {
    denied: 'Blocked in this browser. Allow notifications in its site settings.',
    'needs-install': 'On an iPhone or iPad: Share › Add to Home Screen, then open Harbour from there.',
    unsupported: 'This browser cannot receive notifications.',
  };
  return (
    <Note role="status" testId="notifications-blocked">
      {text[support]}
    </Note>
  );
}

/** A switch on a row, with the test id the e2e suite reads. */
function Kind({ line, label, hint, on, onChange, testId }: { line: 'handoff' | 'mail' | 'bell' | 'quickview'; label: string; hint?: string; on: boolean; onChange: (on: boolean) => void; testId: string }) {
  return <Row line={line} label={label} hint={hint} testId={testId} control={<Switch on={on} onChange={onChange} label={label} />} />;
}

function Kinds({ device, accounts, adult }: { device: PushSubscriptionInfo; accounts: MailAccount[]; adult: boolean }) {
  const change = usePushStore((s) => s.change);
  const apply = (c: PushChange) => change(device.id, c).catch(() => toastError('That could not be saved.'));
  const has = (kind: PushKind) => device.kinds.includes(kind);
  const setKind = (kind: PushKind, on: boolean) => apply({ kinds: on ? [...device.kinds, kind] : device.kinds.filter((k) => k !== kind) });
  const ids = accounts.map((a) => a.id);
  return (
    <Group title="Tell me about" label="Kinds">
      <Kind line="handoff" label="Care questions and check-ins" on={has('care')} onChange={(on) => setKind('care', on)} testId="notify-care" />
      {adult ? <Kind line="mail" label="New mail" hint="Your Inbox and the Home mailbox" on={has('mail')} onChange={(on) => setKind('mail', on)} testId="notify-mail" /> : null}
      {adult && has('mail') ? (
        <div data-testid="notify-mail-options">
          <Kind line="quickview" label="Show sender and subject" on={device.preview} onChange={(on) => apply({ preview: on })} testId="notify-preview" />
          {accounts.length > 1 ? (
            <fieldset className="px-3.5 pb-2 pl-[56px]">
              <legend className="sr-only">Accounts</legend>
              {accounts.map((a) => (
                <label key={a.id} className="flex min-h-11 items-center gap-2.5 text-[13.5px] text-[var(--ink)]">
                  <input
                    type="checkbox"
                    className="h-4 w-4 accent-[var(--coral)]"
                    checked={device.mailAccounts.length === 0 || device.mailAccounts.includes(a.id)}
                    onChange={(event) => apply({ mailAccounts: toggleAccount(device.mailAccounts, ids, a.id, event.target.checked) })}
                  />
                  {a.name || a.address}
                </label>
              ))}
            </fieldset>
          ) : null}
        </div>
      ) : null}
      <Kind line="bell" label="Event reminders" hint="When this phone’s calendar lacks Harbour" on={has('reminder')} onChange={(on) => setKind('reminder', on)} testId="notify-reminder" />
    </Group>
  );
}

export function NotificationsSettings() {
  const me = useMePerson();
  const adult = me?.role === 'adult';
  const { subscriptions, loaded, busy, error } = usePushStore();
  const device = usePushStore(selectThisDevice);
  const [accounts, setAccounts] = useState<MailAccount[]>([]);
  const support = useMemo(() => pushSupport(readPushEnv(window)), []);

  useEffect(() => {
    void usePushStore.getState().load();
  }, []);
  useEffect(() => {
    if (!adult) return;
    let live = true;
    listAccounts().then(
      (list) => live && setAccounts(list),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [adult]);

  const others = subscriptions.filter((s) => s.id !== device?.id);
  const pushStore = usePushStore.getState;
  return (
    <div className="space-y-6" data-testid="notifications-settings">
      {support !== 'supported' ? (
        <Blocked support={support} />
      ) : (
        <Group label="This device">
          <Row
            line="bell"
            label={device ? `On for ${device.label || 'this device'}` : 'This device'}
            hint={device ? undefined : 'Off'}
            testId={device ? 'notifications-on' : undefined}
            control={!loaded ? <span role="status" className="text-[13px] text-[var(--ink-2)]">Loading…</span> : <Switch on={device !== null} disabled={busy} label="Notifications on this device" onChange={(on) => void (on ? pushStore().turnOn() : pushStore().turnOff())} />}
          />
        </Group>
      )}
      {error ? (
        <Note role="alert" testId="notifications-error">
          {error}
        </Note>
      ) : null}
      {support === 'supported' && device ? <Kinds device={device} accounts={accounts} adult={adult} /> : null}
      {others.length > 0 ? (
        <Group title="Other devices">
          {others.map((s) => (
            <Row
              key={s.id}
              line="smartphone"
              label={s.label || 'A device'}
              testId="notification-device"
              control={
                <button type="button" className={ROW_BUTTON} aria-label={`Remove ${s.label || 'this device'}`} onClick={() => void pushStore().remove(s.id).catch(() => toastError('That device could not be removed.'))}>
                  Remove
                </button>
              }
            />
          ))}
        </Group>
      ) : null}
    </div>
  );
}
