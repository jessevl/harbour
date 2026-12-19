/**
 * @file snoozeAt.ts
 * @description Snoozes a thread until an instant and says it in words for the toast ("tomorrow 07:30"). A function of its own so the menu components export only components.
 * Used by: SnoozeMenu and useThreadMenu.
 */
import { nowIn } from '@/lib/calendarDates';
import { laterWords } from '@/lib/compose';
import { useMailStore } from '@/stores/mailStore';

export function snoozeUntil(thread: string, at: string, tz: string): void {
  void useMailStore.getState().snooze(thread, at, laterWords(at, nowIn(tz).date));
}
