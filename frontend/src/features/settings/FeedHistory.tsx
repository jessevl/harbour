/**
 * @file FeedHistory.tsx
 * @description History of the Work ICS feed: the last checks, newest first, each as a line ("Unchanged · 304", "2 changed · 200", "Failed · could not be reached") with its time, and the conflict note when the provider's version was kept. A check that finds nothing new shows as 304 because Harbour asks the feed whether it changed before it downloads anything.
 * Used by: the Work ICS feed page.
 */
import { useEffect, useState } from 'react';
import { getHistory } from '@/api/connectorsApi';
import type { HistoryEntry } from '@/api/connectorsTypes';
import { historyLine, whenWords } from '@/lib/connectors';

export function FeedHistory({ connector, version }: { connector: string; version: string }) {
  const [entries, setEntries] = useState<HistoryEntry[] | null>(null);
  const [failed, setFailed] = useState(false);

  // `version` changes when a check finished (the connector's last check time), so the list follows it.
  useEffect(() => {
    let live = true;
    void getHistory(connector)
      .then((list) => live && (setEntries(list), setFailed(false)))
      .catch(() => live && setFailed(true));
    return () => {
      live = false;
    };
  }, [connector, version]);

  if (failed) return <p className="text-sm text-[var(--ink-2)]">The history could not be loaded. Try again in a moment.</p>;
  if (entries === null) return <p role="status" className="text-sm text-[var(--ink-2)]">Loading…</p>;
  if (entries.length === 0) return <p className="text-sm text-[var(--ink-2)]">No check yet. Press Check now.</p>;
  return (
    <ul aria-label="Checks" data-testid="feed-history" className="overflow-clip rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] [&>li+li]:border-t [&>li+li]:border-[var(--line)]">
      {entries.map((entry, index) => (
        <li key={`${entry.at}-${index}`} className="flex items-baseline justify-between gap-3 px-3.5 py-2.5 text-[13.5px]">
          <span>
            {historyLine(entry)}
            {entry.note ? <span className="block text-[12.5px] text-[var(--ink-2)]">{entry.note}</span> : null}
          </span>
          <span className="flex-none text-[12.5px] text-[var(--ink-2)]">{whenWords(entry.at)}</span>
        </li>
      ))}
    </ul>
  );
}
