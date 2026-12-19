/**
 * @file repeatWords.ts
 * @description A repeat rule in words, for chips and panels: "Every Wednesday", "Every day", "Every weekday", "Every Monday, Wednesday and Friday", "Every 2 weeks on Monday", "Every month on the second Tuesday, until 31 Dec 2026", "Every day, 10 times". Reads the RRULE value the server and the typed-entry parser use.
 * Used by: the typed-entry chips, the drag popover and the event panel.
 */
import dayjs from 'dayjs';
import { WEEKDAY_NAMES } from './rruleEdit';

const ORDINALS: Record<string, string> = { '1': 'first', '2': 'second', '3': 'third', '4': 'fourth', '-1': 'last' };

/** Days as a person lists them: "Monday", "Monday and Thursday", "Monday, Wednesday and Friday". */
function listed(days: readonly string[]): string {
  return days.length <= 1 ? (days[0] ?? '') : `${days.slice(0, -1).join(', ')} and ${days[days.length - 1]}`;
}

/** Natural names for the common day sets of a weekly rule: Monday to Friday is "weekday", Saturday and Sunday "weekend", all seven "day"; null for any other set. */
function namedSet(codes: readonly string[]): string | null {
  const set = [...codes].sort().join(',');
  if (set === 'FR,MO,TH,TU,WE') return 'weekday';
  if (set === 'SA,SU') return 'weekend';
  if (set === 'FR,MO,SA,SU,TH,TU,WE') return 'day';
  return null;
}

/** "Every Wednesday", "Every day", "Every 2 weeks", "Every month on the second Tuesday, 10 times". */
export function describeRepeat(rrule: string): string {
  const parts = Object.fromEntries(rrule.split(';').map((part) => part.split('=') as [string, string]));
  const interval = Number(parts.INTERVAL ?? '1');
  const unit = { DAILY: 'day', WEEKLY: 'week', MONTHLY: 'month', YEARLY: 'year' }[parts.FREQ ?? ''] ?? 'week';
  const nth = parts.FREQ === 'MONTHLY' ? /^(-?\d)([A-Z]{2})$/.exec(parts.BYDAY ?? '') : null;
  const days = nth ? [] : (parts.BYDAY ?? '').split(',').filter(Boolean).map((day) => WEEKDAY_NAMES[day.slice(-2)] ?? day);
  const nthWords = nth ? `the ${ORDINALS[nth[1] ?? ''] ?? nth[1]} ${WEEKDAY_NAMES[nth[2] ?? ''] ?? nth[2]}` : '';

  const codes = nth ? [] : (parts.BYDAY ?? '').split(',').filter(Boolean).map((day) => day.slice(-2));
  const named = parts.FREQ === 'WEEKLY' ? namedSet(codes) : null;

  let words: string;
  if (interval === 1 && parts.FREQ === 'WEEKLY' && named) words = `Every ${named}`;
  else if (interval === 1 && parts.FREQ === 'WEEKLY' && days.length > 0) words = `Every ${listed(days)}`;
  else if (named) words = `Every ${interval} weeks, on ${named === 'day' ? 'every day' : `${named}s`}`;
  else if (interval === 1) words = `Every ${unit}${nthWords ? ` on ${nthWords}` : ''}`;
  else words = `Every ${interval} ${unit}s${days.length > 0 ? ` on ${listed(days)}` : ''}${nthWords ? ` on ${nthWords}` : ''}`;

  if (parts.COUNT) return `${words}, ${parts.COUNT === '1' ? 'once' : `${parts.COUNT} times`}`;
  const until = parts.UNTIL;
  if (until && /^\d{8}/.test(until)) return `${words}, until ${dayjs(`${until.slice(0, 4)}-${until.slice(4, 6)}-${until.slice(6, 8)}`).format('D MMM YYYY')}`;
  return words;
}
