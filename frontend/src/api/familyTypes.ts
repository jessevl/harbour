/**
 * @file familyTypes.ts
 * @description The shapes of docs/api/family.md that the app reads: where someone is and the open question (the family home page's, `GET /api/home`), the dishes Plan dinner suggests and the family space settings.
 * Used by: the family and home APIs, the family home page, the meal editor and Settings › Week and holidays.
 */
/** What a person is doing at the moment (or at 09:00 on another day), as far as the caller may know it. */
export interface Whereabouts {
  kind: 'home' | 'place' | 'online' | 'office' | 'out' | 'busy';
  label: string;
  /** "HH:MM" when the thing ends today, else null. */
  until: string | null;
}

/** The one open question of the day. `action` says what answering it does: `plan-dinner` opens the dinner editor on `date`, `open-mail` opens the thread, `open-care` opens the calendar on `date`. */
export interface TodayQuestion {
  kind: 'care' | 'finding' | 'dinner';
  text: string;
  date?: string;
  thread?: string;
  action: string;
}

/** A dish the household made before (`GET /api/family/dishes`). */
export interface Dish {
  dish: string;
  /** `YYYY-MM-DD` of the latest day it was made or planned. */
  last: string;
  times: number;
}

/** A calendar that may be the term calendar. */
export interface CalendarChoice {
  id: string;
  name: string;
  /** One of the school holidays lists Harbour ships (`builtin:school-nl-midden`); absent from older servers. */
  builtin?: boolean;
  /** For a built-in list, the last day its dates cover (`YYYY-MM-DD`). */
  until?: string;
}

/** A country Harbour has public holiday rules for. */
export interface HolidayCountry {
  code: string;
  name: string;
}

/** The family space settings (`GET /api/family/settings`, adults). */
export interface FamilySettings {
  /** A collection id, or empty. */
  termCalendar: string;
  /** "HH:MM". */
  dinnerTime: string;
  /** The household's first day of the week. */
  weekStart: 'monday' | 'sunday';
  calendars: CalendarChoice[];
  /** The country of the public holidays, empty for none; absent from older servers. */
  country?: string;
  countries?: HolidayCountry[];
  version: string;
}

/** What a PATCH may change; `country: ''` means no public holidays. */
export interface FamilySettingsPatch {
  termCalendar?: string;
  dinnerTime?: string;
  weekStart?: FamilySettings['weekStart'];
  country?: string;
}
