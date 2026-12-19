/**
 * @file TryAgain.tsx
 * @description What a mail list says when it could not be loaded: its words and a Try again button, instead of looking empty.
 * Used by: the thread list, Drafts and Scheduled.
 */
export function TryAgain({ children, onRetry, testId }: { children: string; onRetry: () => void; testId: string }) {
  return (
    <div role="status" className="flex flex-col items-start gap-2 py-6 text-sm text-[var(--ink-2)]" data-testid={testId}>
      <p>{children}</p>
      <button type="button" onClick={onRetry} className="h-9 rounded-full border border-[var(--line-2)] px-4 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11">
        Try again
      </button>
    </div>
  );
}
