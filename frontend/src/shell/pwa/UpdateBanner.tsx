/**
 * @file UpdateBanner.tsx
 * @description When a new version of the app is installed and waiting (or has taken over because another tab's Reload was pressed), says so and offers "Reload": this page reloads once the new worker has taken over. Nothing reloads by itself, not even when another tab updates, so an edit in progress is never interrupted.
 *
 * Used by: PWAHost.
 */
interface UpdateBannerProps {
  onReload: () => void;
}

export function UpdateBanner({ onReload }: UpdateBannerProps) {
  return (
    <div role="status" data-testid="update-banner" className="fixed inset-x-3.5 top-3.5 z-[160] flex items-center gap-3 rounded-full border border-[var(--line-2)] bg-[var(--paper)] py-1.5 pl-4 pr-1.5 shadow-[var(--shadow-float)] md:inset-x-auto md:left-1/2 md:-translate-x-1/2">
      <span className="flex-1 text-sm text-[var(--ink)]">A new version of Harbour is ready<span aria-hidden="true"> ·</span></span>
      <button type="button" onClick={onReload} className="min-h-11 rounded-full bg-[var(--coral-strong)] px-4 text-sm font-medium text-white focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] focus-visible:outline-none">
        Reload
      </button>
    </div>
  );
}
