/**
 * @file Tag.tsx
 * @description A small neutral tag on the paper's third fill ("In jelle@example.org"); never coral, never a person's hue.
 * Used by: the mail reader's head.
 */
export function Tag({ label }: { label: string }) {
  return <span className="inline-flex h-5 flex-shrink-0 items-center rounded-full bg-[var(--paper-3)] px-2 text-[11.5px] font-medium leading-none text-[var(--ink-2)]">{label}</span>;
}
