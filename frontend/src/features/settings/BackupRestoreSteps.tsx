/**
 * @file BackupRestoreSteps.tsx
 * @description Settings › Backups: how to restore a backup, as a row that opens to five short steps. Harbour has no restore button on purpose: a restore replaces everything, and it is unzipping a backup into an empty data folder before Harbour starts (deploy/README.md, "Backups"; `make restore-drill` proves it).
 * Used by: BackupsSettings.
 */
import { Group, Row } from '@frameer/settings';

export function BackupRestoreSteps() {
  return (
    <Group label="Restore a backup">
      <Row line="restore" label="Restore a backup" hint="Done by whoever runs the server" testId="restore-steps">
        <ol className="list-decimal space-y-1 pl-5 text-[13.5px] text-[var(--ink-2)]">
          <li>Download the backup.</li>
          <li>Stop Harbour.</li>
          <li>Move pb_data aside; make a new, empty one.</li>
          <li>Unzip the backup into it (data.db and secret.key at the top).</li>
          <li>Start Harbour.</li>
        </ol>
      </Row>
    </Group>
  );
}
