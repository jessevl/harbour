/**
 * @file onboardingState.ts
 * @description The step machine of onboarding, pure so it is tested without a screen: the six steps, what the person chose, which choices are offered (Gmail is listed for mail but disabled with "comes later"; the mail provider's own calendar is "Likely"), which step comes next, and the list of sign-ins the choices need (`tasks`) with the purpose of each. "I'll do this later" is not a step: the flow saves status `later` from any step, and coming back resumes there. Choices are small enough to be saved with `PUT /api/me/onboarding` (2 KB); a password is never among them.
 * Used by: OnboardingFlow and its steps.
 */
import type { AppSettings, FamilyLevel, Purpose } from '@/api/connectorsTypes';
import type { OnboardingProgress } from '@/api/onboardingApi';

export type Step = 'welcome' | 'email' | 'calendar' | 'contacts' | 'sign-in' | 'done';
export const STEPS: readonly Step[] = ['welcome', 'email', 'calendar', 'contacts', 'sign-in', 'done'];

export type MailChoice = 'outlook' | 'gmail' | 'icloud' | 'work' | 'other';
export type CalendarChoice = 'same' | 'harbour' | 'another' | 'link';
export type ContactsChoice = 'keep' | 'move' | 'fresh';

/** What discovery found for the typed address ("Something else"), as much as the steps need. */
export interface FoundSummary {
  provider: string;
  caldav: boolean;
  carddav: boolean;
}

export interface Choices {
  mail: MailChoice | null;
  /** The address typed under "Something else". */
  address: string;
  found: FoundSummary | null;
  /** A CalDAV and CardDAV server typed by hand ("Enter server details"), when discovery found none. */
  server: string;
  calendar: CalendarChoice[];
  contacts: ContactsChoice | null;
  /** The ids of the sign-in tasks that finished. */
  finished: string[];
  /** Parts of a finished sign-in that did not work (`mail`, `move`), by task id. */
  problems: Record<string, string>;
  level: FamilyLevel;
}

export const EMPTY_CHOICES: Choices = { mail: null, address: '', found: null, server: '', calendar: [], contacts: null, finished: [], problems: {}, level: 'titles' };

export interface MailOption {
  id: MailChoice;
  title: string;
  sub: string;
  /** Set when the tile cannot be picked; the words say why. */
  disabled?: string;
}

export const MAIL_OPTIONS: readonly MailOption[] = [
  { id: 'outlook', title: 'Outlook or Hotmail', sub: 'outlook.com, hotmail, live' },
  { id: 'gmail', title: 'Gmail', sub: 'and Google Workspace', disabled: 'Gmail comes later. Google calendars and contacts can be connected next.' },
  { id: 'icloud', title: 'iCloud Mail', sub: 'icloud.com, me.com' },
  { id: 'work', title: 'Work or school', sub: 'Microsoft 365, Workspace' },
  { id: 'other', title: 'Something else', sub: 'Just type your address, we’ll work it out' },
];

export type Provider = 'microsoft' | 'icloud' | 'caldav';

/** Which sign-ins the admin has set up: Microsoft and Google each need the household's own app (a client ID under Settings › Connectors, and for Google the server's address too). */
export interface Providers {
  microsoft: boolean;
  google: boolean;
}

/** While the settings cannot be read every choice is offered, and the sign-in says what is missing. */
export const ALL_PROVIDERS: Providers = { microsoft: true, google: true };

export function providersFrom(apps: AppSettings): Providers {
  return { microsoft: apps.microsoft.set, google: apps.google.set && apps.returnUrl !== '' };
}

/** Whether a mail choice waits for the admin: Outlook and Work or school sign in with Microsoft. */
export function needsAdmin(mail: MailChoice, providers: Providers): boolean {
  return (mail === 'outlook' || mail === 'work') && !providers.microsoft;
}

/** The sign-in that goes with the mail provider; null for an address with no calendar or contacts server (mail only). */
export function providerOf(choices: Choices): Provider | null {
  switch (choices.mail) {
    case 'outlook':
    case 'work':
      return 'microsoft';
    case 'icloud':
      return 'icloud';
    case 'other':
      return choices.found && (choices.found.caldav || choices.found.carddav) ? 'caldav' : null;
    default:
      return null;
  }
}

/** The mail provider as the person says it: "Outlook", "iCloud", the provider's name or the address's domain. */
export function providerName(choices: Choices): string {
  switch (choices.mail) {
    case 'outlook':
      return 'Outlook';
    case 'work':
      return 'Microsoft 365';
    case 'icloud':
      return 'iCloud';
    case 'other': {
      const named = choices.found?.provider ?? '';
      if (named) return named.charAt(0).toUpperCase() + named.slice(1);
      return choices.address.split('@')[1] ?? 'your provider';
    }
    default:
      return 'your provider';
  }
}

/** Whether the mail provider's account has a calendar and contacts Harbour can connect. */
export function hasCalendar(choices: Choices): boolean {
  const provider = providerOf(choices);
  return provider === 'microsoft' || provider === 'icloud' || (provider === 'caldav' && choices.found?.caldav === true);
}

export function hasContacts(choices: Choices): boolean {
  const provider = providerOf(choices);
  return provider === 'microsoft' || provider === 'icloud' || (provider === 'caldav' && choices.found?.carddav === true);
}

export interface CalendarOption {
  id: CalendarChoice;
  title: string;
  sub: string;
  /** The suggestion: the account just picked for mail. */
  likely: boolean;
}

export function calendarOptions(choices: Choices, providers: Providers = ALL_PROVIDERS): CalendarOption[] {
  const name = providerName(choices);
  const options: CalendarOption[] = [];
  if (hasCalendar(choices)) options.push({ id: 'same', title: `The same ${name} account`, sub: `Stays in ${name}, works both ways`, likely: true });
  options.push({ id: 'harbour', title: 'Start a new one in Harbour', sub: 'Kept on your family’s own server', likely: false });
  options.push({ id: 'another', title: 'Google or iCloud', sub: providers.google ? 'Another account you use' : 'iCloud now; Google needs your admin first', likely: false });
  options.push({ id: 'link', title: 'A link to a calendar', sub: 'Like a work calendar someone shared', likely: false });
  return options;
}

/** What is ticked when the step opens: the provider's own calendar when it has one, else a calendar in Harbour. */
export function defaultCalendar(choices: Choices): CalendarChoice[] {
  return [hasCalendar(choices) ? 'same' : 'harbour'];
}

export function toggleCalendar(list: CalendarChoice[], id: CalendarChoice): CalendarChoice[] {
  return list.includes(id) ? list.filter((x) => x !== id) : [...list, id];
}

export interface ContactsOption {
  id: ContactsChoice;
  title: string;
  sub: string;
}

export function contactsOptions(choices: Choices): ContactsOption[] {
  const name = providerName(choices);
  const options: ContactsOption[] = [];
  if (hasContacts(choices)) {
    options.push({ id: 'keep', title: `Keep them in ${name}`, sub: `Harbour shows and edits them there` });
    options.push({ id: 'move', title: 'Move them into Harbour', sub: `Copied once from ${name}, then kept here` });
  }
  options.push({ id: 'fresh', title: 'Start fresh in Harbour', sub: 'An empty address book' });
  return options;
}

export function defaultContacts(choices: Choices): ContactsChoice {
  return hasContacts(choices) ? 'keep' : 'fresh';
}

/** Whether the step's question has an answer, so Continue can be pressed. */
export function canContinue(step: Step, choices: Choices): boolean {
  switch (step) {
    case 'email':
      return choices.mail !== null && !(choices.mail === 'other' && choices.found === null);
    case 'contacts':
      return choices.contacts !== null;
    default:
      return true;
  }
}

/** The step after `step`, or the same one for the last. Calendar and Contacts are skipped when nothing is asked (never today: both always ask). */
export function nextStep(step: Step): Step {
  const index = STEPS.indexOf(step);
  return STEPS[Math.min(index + 1, STEPS.length - 1)] ?? step;
}

export function previousStep(step: Step): Step {
  const index = STEPS.indexOf(step);
  return STEPS[Math.max(index - 1, 0)] ?? step;
}

/** The number in the progress bar (the seed counts five, and Done shares the fifth). */
export function progressOf(step: Step): number {
  return Math.min(STEPS.indexOf(step) + 1, 5);
}

export const STEP_LABEL: Record<Step, string> = { welcome: 'Welcome', email: 'Email', calendar: 'Calendar', contacts: 'Contacts', 'sign-in': 'Sign in', done: 'Done' };

export type Task =
  | { id: 'primary'; kind: Provider; purpose: Purpose }
  | { id: 'mail'; kind: 'mail-only' }
  | { id: 'another'; kind: 'another'; purpose: Purpose }
  | { id: 'link'; kind: 'link' };

/** The sign-ins the choices need, in the order they are asked: the mail provider's (one sign-in for mail, the calendar and the contacts it was chosen for), then another account's calendar, then a calendar link. */
export function tasks(choices: Choices): Task[] {
  const list: Task[] = [];
  const provider = providerOf(choices);
  if (provider) {
    const contacts = choices.contacts === 'keep' || choices.contacts === 'move' ? (hasContacts(choices) ? (choices.contacts === 'move' ? 'move' : 'keep') : 'none') : 'none';
    list.push({ id: 'primary', kind: provider, purpose: { calendar: choices.calendar.includes('same'), contacts, mail: true, returnTo: '/onboarding' } });
  } else if (choices.mail === 'other') {
    list.push({ id: 'mail', kind: 'mail-only' });
  }
  if (choices.calendar.includes('another')) list.push({ id: 'another', kind: 'another', purpose: { calendar: true, contacts: 'none', mail: false, returnTo: '/onboarding' } });
  if (choices.calendar.includes('link')) list.push({ id: 'link', kind: 'link' });
  return list;
}

/** The first task that has not finished, or null when the sign-in step is over. */
export function pendingTask(choices: Choices): Task | null {
  return tasks(choices).find((task) => !choices.finished.includes(task.id)) ?? null;
}

const FLOW_WORDS: Record<string, string> = {
  mail: 'Your calendar and contacts are connected, but the mail account did not sign in. You can add it again in Settings › Mail accounts.',
  move: 'You are signed in, but the contacts could not be moved yet. Try again from Settings › Connectors.',
  profile: 'Microsoft did not tell Harbour which account this is. Try signing in again.',
  refused: 'The provider did not give Harbour the access it asked for. Try signing in again.',
  unreadable: 'Harbour could not read the provider’s answer. Try signing in again.',
  stopped: 'The sign-in was stopped.',
  error: 'Something went wrong while signing in. Try again.',
};

/** What a finished or failed sign-in's `error` code says. */
export function flowErrorWords(code: string): string {
  return FLOW_WORDS[code] ?? FLOW_WORDS.error ?? '';
}

/** The saved progress as choices, with anything missing or of the wrong type left at its empty value. */
export function choicesFrom(saved: Record<string, unknown>): Choices {
  const text = (value: unknown): string => (typeof value === 'string' ? value : '');
  const mail = MAIL_OPTIONS.find((o) => o.id === saved.mail && !o.disabled)?.id ?? null;
  const calendar = Array.isArray(saved.calendar) ? (['same', 'harbour', 'another', 'link'] as const).filter((id) => (saved.calendar as unknown[]).includes(id)) : [];
  const contacts = (['keep', 'move', 'fresh'] as const).find((id) => id === saved.contacts) ?? null;
  const found = typeof saved.found === 'object' && saved.found !== null ? (saved.found as Record<string, unknown>) : null;
  const problems: Record<string, string> = {};
  if (typeof saved.problems === 'object' && saved.problems !== null) {
    for (const [key, value] of Object.entries(saved.problems)) if (typeof value === 'string') problems[key] = value;
  }
  return {
    mail,
    address: text(saved.address),
    server: text(saved.server),
    found: found ? { provider: text(found.provider), caldav: found.caldav === true, carddav: found.carddav === true } : null,
    calendar: [...calendar],
    contacts,
    finished: Array.isArray(saved.finished) ? saved.finished.filter((x): x is string => typeof x === 'string') : [],
    problems,
    level: (['busy', 'titles', 'everything'] as const).find((l) => l === saved.level) ?? 'titles',
  };
}

/** Where a saved progress resumes: its step while in progress or put off ("I'll do this later" is picked up where it was said), else the start. A finished onboarding has no step to resume. */
export function resumeStep(saved: OnboardingProgress | null): Step {
  if (!saved || saved.status === 'done') return 'welcome';
  return STEPS.find((s) => s === saved.step) ?? 'welcome';
}
