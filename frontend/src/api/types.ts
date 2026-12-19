/**
 * @file types.ts
 * @description The shapes of docs/api/household.md: a person (with their own quick actions on a mail row), the household, the ten hues and the roles (an adult signs in, a kid never does; a contact is a Family-book card that holds care, never in the household's answer). Hand-written until `make gen` produces them from shared/.
 * Used by: the household API, the stores and the people screens.
 */

/** The ten hues a person or a calendar can have. Coral is not one of them (AGENTS.md). */
export const HUES = ['gray', 'brown', 'orange', 'yellow', 'green', 'teal', 'blue', 'purple', 'pink', 'red'] as const;
export type Hue = (typeof HUES)[number];

/** What the server calls a person: an adult signs in (an Admin when the admin flag is on, else a Member), a kid never does. */
export const ROLES = ['adult', 'kid'] as const;
/** `contact` is not a role of the household: it marks a Family-book card that holds care, which the app adds to the people list itself (stores/householdStore). */
export type PersonRole = (typeof ROLES)[number];
export type Role = PersonRole | 'contact';

/** The actions a mail row can carry (docs/api/household.md): what a thread's menu already does. lib/quickActions has their words and icons. */
export const QUICK_ACTION_IDS = ['archive', 'read', 'snooze', 'delete', 'star', 'move', 'remind', 'spam'] as const;
export type QuickActionId = (typeof QUICK_ACTION_IDS)[number];

/** A person's quick actions: up to four in the desktop row's hover tray, in order, and one for each swipe on a phone (null: that way stays still). */
export interface QuickActionChoice {
  hover: QuickActionId[];
  swipeRight: QuickActionId | null;
  swipeLeft: QuickActionId | null;
}

export interface Person {
  id: string;
  name: string;
  initial: string;
  hue: Hue;
  role: Role;
  admin: boolean;
  /** The household's first admin, who stays an adult admin and cannot be removed; absent for everyone else. */
  owner?: boolean;
  /** Shown only to adults and to the person themself; others get an empty string. */
  email: string;
  hasSignIn: boolean;
  /** `YYYY-MM-DD` or an empty string. */
  birthDate: string;
  /** Free text, for example "group 5". */
  schoolGroup: string;
  /** Only in the signed-in person's own entry, and only once they have chosen; without it the app shows its defaults (lib/quickActions). */
  quickActions?: QuickActionChoice;
}

export interface Household {
  id: string;
  name: string;
  timeZone: string;
  /** The household's first day of the week (Settings › Week and holidays); a household answer from before it existed has none, which is Monday. */
  weekStart?: 'monday' | 'sunday';
  /** Adults first, then kids by birth date; the app appends the contacts that hold care (role `contact`). */
  people: Person[];
}
