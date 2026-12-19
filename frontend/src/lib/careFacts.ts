/**
 * @file careFacts.ts
 * @description The words of one fact of a sick-day option in the household's words ("Free until 12:30", "Jelle drops off 08:30", "2 meetings: 10:00, 14:00").
 * Used by: the sick sheet.
 */
import type { Fact } from '@/api/careTypes';
import type { PeopleById } from '@/ui/care/careWords';

const noon = (date: string): Date => new Date(`${date}T12:00:00Z`);

const WEEKDAY_PLURAL = ['Sundays', 'Mondays', 'Tuesdays', 'Wednesdays', 'Thursdays', 'Fridays', 'Saturdays'];

/** The words of one fact (care.md "Sick days"); an unknown fact says nothing. */
export function factWords(fact: Fact, gap: { date: string } | null, people: PeopleById): string {
  const str = (key: string): string => (typeof fact[key] === 'string' ? fact[key] : '');
  switch (fact.kind) {
    case 'free':
      return fact.weekdayAllMonth === true && gap ? `Free on ${WEEKDAY_PLURAL[noon(gap.date).getUTCDay()] ?? 'that day'} this month` : 'Free that day';
    case 'where': {
      const values = Array.isArray(fact.values) ? fact.values.filter((v): v is string => typeof v === 'string') : [];
      const places = values.map((v) => (v === 'helper-theirs' ? 'theirs' : v === 'helper-ours' ? 'ours' : '')).filter(Boolean);
      return `At ${places.join(' or ') || 'theirs'}`;
    }
    case 'drop':
      return `${people.get(str('by'))?.name ?? 'Someone'} drops off ${str('time')}`;
    case 'hours':
      return `${str('from')} to ${str('to')}`;
    case 'price':
      return `${str('text')}${typeof fact.children === 'number' && fact.children > 1 ? `, ${fact.children} children` : ''}`;
    case 'meetings': {
      const starts = Array.isArray(fact.starts) ? fact.starts.filter((v): v is string => typeof v === 'string') : [];
      const count = typeof fact.count === 'number' ? fact.count : starts.length;
      return count === 0 ? 'No meetings' : `${count} ${count === 1 ? 'meeting' : 'meetings'}: ${starts.join(', ')}`;
    }
    case 'home-day':
      return 'Work from home';
    case 'office':
      return 'At the office';
    case 'free-until':
      return `Free until ${str('time')}`;
    default:
      return '';
  }
}
