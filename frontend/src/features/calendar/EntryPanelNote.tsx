/**
 * @file EntryPanelNote.tsx
 * @description What the side panel says while the typed New event line is open and nothing else is: what the line is doing and its three keys, instead of the empty panel's "Open an event, a person or a message", which is not what is on screen.
 * Used by: the calendar page (through PanelContent).
 */
export function EntryPanelNote() {
  return (
    <p data-testid="entry-panel-note" className="px-5 py-4 text-[14px] leading-relaxed text-[var(--ink-2)]">
      Type the event in the line above the calendar. Enter adds it, Tab brings every field here, Esc drops it.
    </p>
  );
}
