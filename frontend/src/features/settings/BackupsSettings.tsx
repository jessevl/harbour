/**
 * @file BackupsSettings.tsx
 * @description Settings › Backups (admins only), over PocketBase's own backups: the one safety fact (a backup holds secret.key), Make a backup now with how much is written while it runs, the backups with their date and size, and for the owner Download, Remove (asks first) and the nightly backup with how many to keep. Restoring is done outside Harbour, before it starts; the page gives the steps (BackupRestoreSteps).
 * Used by: the settings page.
 */
import { useCallback, useEffect, useState } from 'react';
import { Select, toastError, toastSuccess } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { backupLink, deleteBackup, getBackups, makeBackup, setBackupSchedule, type BackupFile, type BackupsView } from '@/api/backupsApi';
import { sizeLabel } from '@/lib/compose';
import { backupLine } from '@/lib/securityWords';
import { requestErrorMessage } from '@/stores/authStore';
import { useMePerson } from '@/stores/mePerson';
import { Group, Note, Row, Switch } from '@frameer/settings';
import { ROW_BUTTON, SAVE_BUTTON } from '@frameer/settings';
import { BackupRestoreSteps } from './BackupRestoreSteps';

const KEEP = [3, 7, 14, 30];
/** How often the page asks how far a backup got while one is being made. */
const POLL_MS = 1500;

export function BackupsSettings() {
  const me = useMePerson();
  const [view, setView] = useState<BackupsView | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [starting, setStarting] = useState(false);
  const admin = me?.admin === true && me.role === 'adult';

  const load = useCallback(
    () =>
      getBackups().then(
        (next) => {
          setView(next);
          setError(null);
        },
        (cause: unknown) => setError(requestErrorMessage(cause, 'Could not read the backups')),
      ),
    [],
  );
  useEffect(() => {
    if (admin) void load();
  }, [admin, load]);
  const making = view?.making ?? null;
  useEffect(() => {
    if (!making) return;
    const timer = window.setInterval(() => void load(), POLL_MS);
    return () => window.clearInterval(timer);
  }, [making, load]);

  if (!admin) {
    return <Note>For the household’s admins.</Note>;
  }

  const start = async () => {
    setStarting(true);
    try {
      await makeBackup();
      await load();
    } catch (cause) {
      toastError(requestErrorMessage(cause, 'Could not start a backup'));
    } finally {
      setStarting(false);
    }
  };
  const download = async (backup: BackupFile) => {
    try {
      window.location.assign(await backupLink(backup.key));
    } catch (cause) {
      toastError(requestErrorMessage(cause, 'Could not download the backup'));
    }
  };
  const remove = (backup: BackupFile) =>
    useConfirmStore.getState().requestConfirm({
      title: 'Remove this backup?',
      message: `${backupLine(backup)}. It is deleted from the server for good; a copy you downloaded stays yours.`,
      confirmLabel: 'Remove',
      variant: 'danger',
      onConfirm: () => {
        deleteBackup(backup.key)
          .then(() => toastSuccess('Backup removed'))
          .catch((cause: unknown) => toastError(requestErrorMessage(cause, 'Could not remove the backup')))
          .finally(() => void load());
      },
    });
  const schedule = (enabled: boolean, keep: number) =>
    setBackupSchedule(enabled, keep).then(
      (next) => setView((v) => (v ? { ...v, schedule: next } : v)),
      (cause: unknown) => toastError(requestErrorMessage(cause, 'Could not change the nightly backup')),
    );

  const canManage = view?.canManage === true;
  const keepChoices = view ? [...new Set([...KEEP, view.schedule.keep])].sort((a, b) => a - b) : KEEP;
  return (
    <div className="space-y-6" data-testid="backups-settings">
      <Note role="alert">A backup holds the server’s key, secret.key, which opens every mail password and sign-in. Keep it as safe as the server.</Note>
      {error ? <Note role="alert" testId="backups-error">{error}</Note> : null}
      <Group title="Backups" label="Backups" foot={view && !canManage ? `Only ${view.owner || 'the server’s owner'} can download, remove and schedule backups.` : 'Download one now and then: a backup only on the server is lost with its disk.'}>
        <Row
          line="database"
          label={making ? `Making a backup… ${sizeLabel(making.bytes)} written` : 'Make a backup now'}
          hint={view?.failed && !making ? `The last backup failed: ${view.failed}` : 'Mail stays at the provider and is left out.'}
          control={
            <button type="button" aria-label="Make a backup now" className={SAVE_BUTTON} disabled={starting || making !== null || view === null} onClick={() => void start()}>
              {making || starting ? 'Making…' : 'Make'}
            </button>
          }
        />
        {making ? (
          <div role="status" aria-live="polite" className="px-3.5 pb-3">
            <progress aria-label="Backup progress" className="h-1.5 w-full accent-[var(--ink-2)]" />
          </div>
        ) : null}
        {view && view.backups.length === 0 ? <Row line="restore" label="No backups yet" hint="A backup you make, or a nightly one, shows up here." /> : null}
        {view?.backups.map((b) => (
          <Row
            key={b.key}
            line="restore"
            label={backupLine(b)}
            hint={<span className="font-mono text-[12px]">{b.key}</span>}
            testId="backup-row"
            control={
              canManage ? (
                <span className="flex flex-none gap-1.5">
                  <button type="button" className={ROW_BUTTON} aria-label={`Download ${b.key}`} onClick={() => void download(b)}>
                    Download
                  </button>
                  <button type="button" className={ROW_BUTTON} aria-label={`Remove ${b.key}`} disabled={making?.name === b.key} onClick={() => remove(b)}>
                    Remove
                  </button>
                </span>
              ) : undefined
            }
          />
        ))}
      </Group>

      {view ? (
        <Group title="Nightly" label="Nightly backup" foot={view.schedule.custom ? 'Set in PocketBase’s dashboard; switching it here sets it back to nightly.' : 'About 2:15 at night. Backups made by hand stay until removed.'}>
          <Row line="timer" label="Back up every night" control={<Switch label="Back up every night" on={view.schedule.enabled} disabled={!canManage} onChange={(on) => void schedule(on, view.schedule.keep)} />} />
          <Row
            line="rows"
            label={<span id="backup-keep">Keep</span>}
            control={
              <Select aria-labelledby="backup-keep" value={String(view.schedule.keep)} disabled={!canManage} onChange={(value) => void schedule(view.schedule.enabled, Number(value))} options={keepChoices.map((n) => ({ value: String(n), label: `${n} nightly` }))} />
            }
          />
        </Group>
      ) : null}

      <BackupRestoreSteps />
    </div>
  );
}
