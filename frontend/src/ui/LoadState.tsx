/**
 * @file LoadState.tsx
 * @description What a screen shows while it has nothing to show yet, the same everywhere: placeholder bars after 200 ms (PlaceholderRows; what was seen before shows at once and never gets here), or, when the request failed and the device holds nothing, what could not be loaded in words with Try again. Offline the words say so instead ("Not on this device yet. … comes when you are back online."), with Try again still there for when the connection is back. `LoadFailed` is the failure alone, for a place that keeps its own loading words (a pane's list, a side panel); `compact` fits it into a pane.
 * Used by: the calendar page and the phone's Calendar tab, Meals and its pane, Care's pane, the care day panels and the plan.
 */
import { useSyncStore } from '@/stores/syncStore';
import { PlaceholderRows } from './PlaceholderRows';

const RETRY = 'h-9 rounded-full border border-[var(--line-2)] px-4 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const RETRY_COMPACT = 'h-8 rounded-full border border-[var(--line-2)] px-3 text-[12.5px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export interface LoadFailedProps {
  /** What could not be loaded, in a sentence ("The week could not be loaded."). */
  message: string;
  /** The sentence without a connection ("Not on this device yet. This week comes when you are back online."); the message when not given. */
  offline?: string;
  onRetry: () => void;
  /** Smaller, for a pane's list or a side panel. */
  compact?: boolean;
}

export function LoadFailed({ message, offline, onRetry, compact = false }: LoadFailedProps) {
  const isOffline = !useSyncStore((s) => s.isOnline);
  return (
    <div role="alert" data-testid="load-failed" className={compact ? 'flex flex-col items-start gap-2 px-2 py-1' : 'flex flex-col items-start gap-3 px-[22px] py-8'}>
      <p className={compact ? 'text-[13px] text-[var(--ink)]' : 'text-sm text-[var(--ink)]'}>{isOffline && offline ? offline : message}</p>
      <button type="button" onClick={onRetry} className={compact ? RETRY_COMPACT : RETRY}>
        Try again
      </button>
    </div>
  );
}

interface Props extends LoadFailedProps {
  failed: boolean;
  /** What the screen is doing, for screen readers ("Loading the calendar"). */
  label: string;
  rows?: number;
  rowHeight?: number;
}

export function LoadState({ failed, label, rows, rowHeight, ...failure }: Props) {
  // The page's frame is already drawn; after 200 ms of nothing the list's place shows placeholder bars.
  if (!failed) return <PlaceholderRows label={label} rows={rows} rowHeight={rowHeight} />;
  return <LoadFailed {...failure} />;
}
