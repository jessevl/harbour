/**
 * @file homeLanes.ts
 * @description The family home page's words, pure so each is a table in a test: a person's lane (what they do next and when: "09:00", "all day", "till 15:00", "16:30 · M" when someone takes them), the dinner row ("Pasta pesto · Jelle"), and where the open question leads inside the app (a dinner or a care day opens that day on the calendar).
 * Used by: features/home.
 */
import type { Meal } from '@/api/davTypes';
import type { HomePerson } from '@/api/homeApi';
import type { TodayQuestion } from '@/api/familyTypes';
import type { Person } from '@/api/types';

export interface Lane {
  what: string;
  when: string;
}

/** What a lane says for a person: the next item, or where they are when the answer has none. */
export function laneOf(entry: HomePerson, people: readonly Pick<Person, 'id' | 'initial'>[]): Lane {
  const next = entry.next;
  if (!next) return { what: entry.where.label || 'Home', when: entry.where.until ? `till ${entry.where.until}` : '' };
  const taker = next.with ? people.find((p) => p.id === next.with)?.initial : undefined;
  let when = '';
  if (next.start) when = next.start.slice(11, 16);
  else if (next.until) when = `till ${next.until}`;
  else if (next.allDay) when = 'all day';
  return { what: next.summary || entry.where.label, when: taker ? `${when} · ${taker}` : when };
}

/** "Pasta pesto · Jelle", "No cooking · At Oma’s", "Pizza · Anyone", or null when nothing is planned. */
export function dinnerWords(meal: Meal | null, people: readonly Pick<Person, 'id' | 'name'>[]): string | null {
  if (!meal) return null;
  if (meal.noCooking) return meal.reason ? `No cooking · ${meal.reason}` : 'No cooking';
  const dish = meal.dish.trim();
  if (meal.anyone) return dish ? `${dish} · Anyone` : 'Anyone';
  if (!dish) return null;
  const cook = people.find((p) => p.id === meal.cook)?.name;
  return cook ? `${dish} · ${cook}` : dish;
}

/** Where answering the question goes inside the app, and what the button says. */
export function questionLink(question: TodayQuestion): { href: string; label: string } {
  if (question.action === 'plan-dinner' && question.date) return { href: `/calendar?date=${question.date}`, label: 'Plan dinner' };
  if (question.action === 'open-mail' && question.thread) return { href: '/mail', label: 'Open' };
  if (question.action === 'open-care' && question.date) return { href: `/calendar?date=${question.date}`, label: 'Open' };
  return { href: '/calendar', label: 'Open' };
}
