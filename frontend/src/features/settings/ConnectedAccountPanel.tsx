/**
 * @file ConnectedAccountPanel.tsx
 * @description The connected account panel, opened in a connection's row on Connected accounts (your own) and in a person's row on Storage (an admin's view of everyone's): for one connection, who connected it and how it is doing (with Reconnect when the provider refused it), what Harbour may do (read and edit the calendar and the contacts, or read only), what the family sees of the events (Busy, Titles, Everything), Copy in Harbour (live only or a copy; going to live only asks first, since the copy is emptied), where new family events go, which calendars and books are kept, Check now, Move into Harbour, which asks first, with its progress ("Moving 214 of 312"), and Disconnect with and without keeping what was copied. Only the owner changes a connection; other adults see its state, and an admin may Disconnect.
 * Used by: ConnectorsSettings, StorageRows.
 */
import { useState } from 'react';
import { Segmented, toastError, toastSuccess } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import type { Connector, ConnectorPatch, Revoke } from '@/api/connectorsTypes';
import { collectionWords, stateOf, whenWords } from '@/lib/connectors';
import { requestErrorMessage } from '@/stores/authStore';
import { useConnectorsStore } from '@/stores/connectorsStore';
import { PRIMARY_BUTTON, QUIET_BUTTON } from '@/ui/connect/buttons';
import { Reconnect } from '@/ui/connect/Reconnect';
import { PersonAvatar } from '@/ui/PersonAvatar';
import type { Person } from '@/api';

const KICK = 'text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]';
const BOX = 'h-4 w-4 accent-[var(--coral)]';

function finishWords(revoke: Revoke, connector: Connector): string {
  if (revoke === 'forget-only') return connector.provider === 'icloud' ? 'Disconnected. Revoke the app password at account.apple.com to finish.' : 'Disconnected. Remove Harbour at account.microsoft.com to finish.';
  return 'Disconnected.';
}

function Disconnect({ connector, onGone }: { connector: Connector; onGone: () => void }) {
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const go = async (keep: boolean) => {
    setBusy(true);
    try {
      const revoke = await useConnectorsStore.getState().disconnect(connector.id, keep);
      toastSuccess(finishWords(revoke, connector));
      onGone();
    } catch (error) {
      toastError(requestErrorMessage(error, 'Could not disconnect'));
      setBusy(false);
    }
  };
  if (!asking) {
    return (
      <button type="button" className="self-center text-[13.5px] font-medium text-[var(--coral-ink)] outline-none hover:underline focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]" onClick={() => setAsking(true)}>
        Disconnect
      </button>
    );
  }
  return (
    <div role="group" aria-label={`Disconnect ${connector.label}`} className="flex flex-col gap-2 rounded-[var(--radius-list)] bg-[var(--paper-2)] px-3.5 py-3 text-[13.5px]">
      <span>What should happen to the calendar and contacts Harbour copied from {connector.label}?</span>
      <button type="button" className={QUIET_BUTTON} disabled={busy} onClick={() => void go(true)}>Disconnect and keep what is copied</button>
      <button type="button" className={QUIET_BUTTON} disabled={busy} onClick={() => void go(false)}>Disconnect and delete the copies</button>
      <button type="button" className="self-start text-[13px] text-[var(--ink-2)] underline underline-offset-2" onClick={() => setAsking(false)}>Cancel</button>
    </div>
  );
}

export function ConnectedAccountPanel({ connector, owner, mine, admin, onGone }: { connector: Connector; owner: Person | undefined; mine: boolean; admin: boolean; onGone: () => void }) {
  const [busy, setBusy] = useState(false);
  const [reconnecting, setReconnecting] = useState(false);
  const { words, tone } = stateOf(connector);
  const who = mine ? 'you' : (owner?.name ?? 'them');
  const whose = mine ? 'your' : `${owner?.name ?? 'their'}’s`;
  const { permissions } = connector;
  const calendar = permissions.calendar !== 'none';
  const contacts = permissions.contacts !== 'none';

  const patch = (change: ConnectorPatch) =>
    useConnectorsStore
      .getState()
      .patch(connector.id, change)
      .catch((error: unknown) => toastError(requestErrorMessage(error, 'Could not save that')));

  const check = async () => {
    setBusy(true);
    try {
      await useConnectorsStore.getState().syncNow(connector.id);
    } catch (error) {
      toastError(requestErrorMessage(error, 'Could not check now'));
    } finally {
      setBusy(false);
    }
  };

  const what = calendar && contacts ? 'calendar and contacts' : calendar ? 'calendar' : 'contacts';

  // Neither can be taken back here: the copy is emptied, the move is for good. Each asks first and says what happens.
  const askLiveOnly = () =>
    useConfirmStore.getState().requestConfirm({
      title: 'Keep no copy in Harbour?',
      message: `Harbour empties its copy of ${whose} calendar and reads it from ${connector.label} each time. When ${connector.label} is slow or offline, the week shows nothing from it, and tablets and phones lose it until it answers.`,
      confirmLabel: 'Live only',
      variant: 'danger',
      onConfirm: () => void patch({ copyMode: 'live' }),
    });

  const askMove = () =>
    useConfirmStore.getState().requestConfirm({
      title: `Move ${whose} ${what} into Harbour?`,
      message: `Harbour copies it for good and stops reading it from ${connector.label}; from then on it is changed in Harbour. ${connector.label}’s own copy is left as it is. This cannot be turned back here.`,
      confirmLabel: 'Move into Harbour',
      onConfirm: () => void move(),
    });

  const move = async () => {
    setBusy(true);
    try {
      await useConnectorsStore.getState().move(connector.id, { calendar, contacts });
    } catch (error) {
      toastError(requestErrorMessage(error, 'Could not start the move'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <section id={`connection-${connector.id}`} tabIndex={-1} aria-label={`${owner?.name ?? 'Their'} ${connector.label} connection`} data-testid="connected-account" className="space-y-4 outline-none">
      <div className="flex items-center gap-2.5">
        {owner ? <PersonAvatar initial={owner.initial} hue={owner.hue} size={24} /> : null}
        <h3 className="min-w-0 flex-1 truncate text-[14.5px] font-[650]">{owner?.name ?? 'Someone'} · {connector.label}</h3>
        <span role="status" data-testid="connection-state" data-tone={tone} className={`rounded-full px-2.5 py-0.5 text-xs font-medium ${tone === 'good' ? 'bg-[var(--hue-green-fill)] text-[var(--hue-green-ink)]' : 'bg-[var(--paper-3)] text-[var(--ink)]'}`}>{words}</span>
      </div>
      <p className="text-[13px] leading-[1.45] text-[var(--ink-2)]">
        Connected by {owner?.name ?? 'someone'} with a {connector.provider === 'ics' ? 'link' : `${connector.label} sign-in`}.
        {connector.full && connector.lastSyncAt ? ` Last checked ${whenWords(connector.lastSyncAt)}.` : ''}
      </p>

      {(connector.state === 'revoked' || reconnecting) && mine ? (
        <div className="space-y-2.5 rounded-[var(--radius-list)] bg-[var(--paper-2)] p-3.5" data-testid="reconnect-panel">
          {connector.state === 'revoked' ? <p className="text-[13.5px] font-medium">{connector.stateWords || `${connector.label} needs you to sign in again`}</p> : null}
          {reconnecting ? <Reconnect connector={connector} who={owner?.name ?? 'you'} /> : <button type="button" className={PRIMARY_BUTTON} onClick={() => setReconnecting(true)}>Reconnect</button>}
        </div>
      ) : null}

      {mine && connector.full ? (
        <>
          <div className="space-y-2">
            <h4 className={KICK}>What Harbour may do</h4>
            <ul className="overflow-clip rounded-[var(--radius-list)] border border-[var(--line)] [&>li+li]:border-t [&>li+li]:border-[var(--line)]">
              {(['calendar', 'contacts'] as const).map((kind) => {
                const access = permissions[kind];
                return (
                  <li key={kind}>
                    <label className="flex cursor-pointer items-center gap-2.5 px-3.5 py-2.5 text-[13.5px]">
                      <input type="checkbox" className={BOX} disabled={access === 'none'} checked={access === 'write'} onChange={(event) => void patch({ permissions: { [kind]: event.target.checked ? 'write' : 'read' } })} />
                      {access === 'none' ? (kind === 'calendar' ? 'Your calendar is in Harbour now' : 'Your contacts are in Harbour now') : `Read and edit ${whose} ${kind}`}
                    </label>
                  </li>
                );
              })}
            </ul>
          </div>

          {calendar ? (
            <>
              <div className="space-y-2">
                <h4 className={KICK}>The family sees {whose} events as</h4>
                <Segmented label="What the family sees" value={connector.familyLevel} onChange={(familyLevel) => void patch({ familyLevel })} options={[{ id: 'busy', label: 'Busy' }, { id: 'titles', label: 'Titles' }, { id: 'everything', label: 'Everything' }]} />
              </div>
              <div className="space-y-2">
                <h4 className={KICK}>Copy in Harbour</h4>
                <Segmented label="Copy in Harbour" value={connector.copyMode} onChange={(copyMode) => (copyMode === 'live' && connector.copyMode !== 'live' ? askLiveOnly() : void patch({ copyMode }))} options={[{ id: 'live', label: 'None, live only' }, { id: 'copy', label: 'Keep a copy' }]} />
                <p className="text-[12.5px] leading-[1.45] text-[var(--ink-2)]">A copy keeps {whose} week on the tablets when {connector.label} is slow or offline, and makes moving into Harbour one click later.</p>
              </div>
              <div className="space-y-2">
                <h4 className={KICK}>New family events {who === 'you' ? 'you create' : `${who} creates`}</h4>
                <Segmented label="Where new family events go" value={connector.newEventsTo} onChange={(newEventsTo) => void patch({ newEventsTo })} options={[{ id: 'family', label: 'Family space' }, { id: 'account', label: `${mine ? 'Your' : 'Their'} ${connector.label}` }]} />
              </div>
            </>
          ) : null}

          {connector.collections.length > 1 ? (
            <div className="space-y-2">
              <h4 className={KICK}>Calendars and books kept</h4>
              <ul aria-label="Calendars and books" className="overflow-clip rounded-[var(--radius-list)] border border-[var(--line)] [&>li+li]:border-t [&>li+li]:border-[var(--line)]">
                {connector.collections.map((c) => (
                  <li key={c.id}>
                    <label className="flex cursor-pointer items-center gap-2.5 px-3.5 py-2.5 text-[13.5px]">
                      <input type="checkbox" className={BOX} checked={c.selected} onChange={(event) => void patch({ collections: [{ id: c.id, selected: event.target.checked }] })} />
                      <span className="flex-1">{c.name}</span>
                      <span className="text-[12.5px] text-[var(--ink-2)]">{collectionWords(c, connector.label)}</span>
                    </label>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}

          <div className="flex flex-col gap-2 pt-1">
            {connector.moving ? (
              <p role="status" data-testid="moving" className="rounded-[var(--radius-list)] bg-[var(--paper-2)] px-3.5 py-2.5 text-[13.5px] font-medium">
                {`Moving ${connector.moving.done} of ${connector.moving.total}`}
              </p>
            ) : calendar || contacts ? (
              <button type="button" className={`${QUIET_BUTTON} h-auto min-h-10 justify-start whitespace-normal py-2 text-left`} disabled={busy} onClick={askMove}>
                Move {whose} {what} into Harbour
              </button>
            ) : null}
            <button type="button" className={`${QUIET_BUTTON} self-start`} disabled={busy || connector.state === 'syncing'} onClick={() => void check()}>Check now</button>
            <Disconnect connector={connector} onGone={onGone} />
          </div>
        </>
      ) : (
        <>
          <p className="text-[13px] text-[var(--ink-2)]">Only {owner?.name ?? 'the owner'} changes this connection.</p>
          {admin ? <Disconnect connector={connector} onGone={onGone} /> : null}
        </>
      )}
    </section>
  );
}
