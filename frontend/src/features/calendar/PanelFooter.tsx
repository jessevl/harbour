/**
 * @file PanelFooter.tsx
 * @description The footer of the new event panel, stuck to the bottom of the side panel: Cancel and the one coral action, "Create event". A new event is made on purpose, so it has no automatic save (the event panel has its own footer, SaveStatus).
 * Used by: the new event panel.
 */
interface Props {
  canCreate: boolean;
  onCreate: () => void;
  onCancel: () => void;
}

const BUTTON = 'h-9 rounded-full px-4 text-[13px] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export function PanelFooter({ canCreate, onCreate, onCancel }: Props) {
  return (
    <div className="sticky bottom-0 z-10 mt-auto flex items-center justify-end gap-2 border-t border-[var(--line)] bg-[var(--paper)] px-5 py-3" data-testid="panel-footer">
      <button type="button" onClick={onCancel} className={`${BUTTON} px-3 text-[var(--ink)] hover:bg-[var(--hover)]`}>
        Cancel
      </button>
      <button type="button" onClick={onCreate} disabled={!canCreate} className={`${BUTTON} bg-[var(--coral-strong)] font-semibold text-white hover:opacity-90 disabled:opacity-50`}>
        Create event
      </button>
    </div>
  );
}
