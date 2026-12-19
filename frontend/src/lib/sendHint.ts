/**
 * @file sendHint.ts
 * @description The words for the send shortcut in the compose bar: "⌘ Return to send" on a Mac or an iPhone, "Ctrl+Enter to send" elsewhere (words, not an unlabelled glyph), the same split the format toolbar uses for its shortcuts.
 * Used by: the compose view.
 */
export function sendHint(platform: string = typeof navigator === 'undefined' ? '' : navigator.platform): string {
  return /Mac|iPhone|iPad/.test(platform) ? '⌘ Return to send' : 'Ctrl+Enter to send';
}
