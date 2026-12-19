/**
 * @file MailCacheCard.tsx
 * @description The mail cache row on Settings › Storage (admins): how much of the cache's cap the sealed mail bodies use, how many messages are in it, and Empty. Emptying loses nothing: the provider is the truth for mail, the index and the findings stay, and a body is fetched again when it is opened.
 * Used by: StorageSettings.
 */
import { useCallback, useEffect, useState } from 'react';
import { SegmentBar, toastError, toastSuccess } from '@frameer/components';
import { Group, Row } from '@frameer/settings';
import { ROW_BUTTON } from '@frameer/settings';
import { emptyCache, getCache } from '@/api/composeApi';
import type { CacheInfo } from '@/api/composeTypes';
import { sizeLabel } from '@/lib/compose';

export function MailCacheCard() {
  const [info, setInfo] = useState<CacheInfo | null>(null);
  const [unavailable, setUnavailable] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => getCache().then(setInfo, () => setUnavailable(true)), []);
  useEffect(() => {
    let live = true;
    getCache().then(
      (answer) => live && setInfo(answer),
      () => live && setUnavailable(true),
    );
    return () => {
      live = false;
    };
  }, []);

  if (unavailable) return null;
  return (
    <Group title="Mail cache" label="Mail cache" testId="mail-cache" foot="Mail opened in Harbour, kept sealed so it opens fast. Emptying loses nothing.">
      <Row
        line="database"
        label={<span data-testid="mail-cache-size">{info ? `${sizeLabel(info.bytes)} of ${sizeLabel(info.cap)} · ${info.messages} ${info.messages === 1 ? 'message' : 'messages'}` : 'Reading the size…'}</span>}
        hint={<SegmentBar label="Mail cache used" height={6} total={info?.cap ?? 0} segments={[{ id: 'mail', label: 'Mail', value: info?.bytes ?? 0, color: 'var(--ink-2)' }]} />}
        control={
          <button
            type="button"
            className={ROW_BUTTON}
            disabled={busy || info === null}
            onClick={async () => {
              setBusy(true);
              try {
                await emptyCache();
                toastSuccess('The mail cache is empty. Mail opens from your provider again.');
                await load();
              } catch {
                toastError('The cache could not be emptied.');
              } finally {
                setBusy(false);
              }
            }}
          >
            {busy ? 'Emptying…' : 'Empty'}
          </button>
        }
      />
    </Group>
  );
}
