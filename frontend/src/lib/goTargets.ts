/**
 * @file goTargets.ts
 * @description The jumps after the g key (g then m for Mail, and so on): the letter, where it goes, and what the shortcuts list calls it. One list, so the keyboard handler and the list of shortcuts cannot drift apart.
 * Used by: the keymap (lib/shortcuts.ts) and the shell's global keys.
 */
export const GO_TARGETS: ReadonlyArray<{ key: string; href: string; label: string }> = [
  { key: 'm', href: '/mail', label: 'Mail' },
  { key: 'c', href: '/calendar', label: 'Calendar' },
  { key: 'p', href: '/contacts', label: 'Contacts' },
  { key: 's', href: '/settings', label: 'Settings' },
];
