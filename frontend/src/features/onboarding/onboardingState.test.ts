/**
 * @file onboardingState.test.ts
 * @description The step machine: the order of the steps and the progress bar, Gmail listed but not pickable for mail, the mail provider's calendar offered as "Likely" (only when the provider has one), the contacts choices, which sign-ins the choices need and in what purpose, what resumes after a reload, and that nothing unknown survives the saved choices.
 */
import { describe, expect, it } from 'vitest';
import {
  EMPTY_CHOICES,
  MAIL_OPTIONS,
  STEPS,
  calendarOptions,
  canContinue,
  choicesFrom,
  contactsOptions,
  defaultCalendar,
  defaultContacts,
  flowErrorWords,
  nextStep,
  pendingTask,
  previousStep,
  progressOf,
  providerOf,
  resumeStep,
  tasks,
  toggleCalendar,
  type Choices,
} from './onboardingState';

const outlook: Choices = { ...EMPTY_CHOICES, mail: 'outlook' };
const fastmail: Choices = { ...EMPTY_CHOICES, mail: 'other', address: 'mila@fastmail.fake.harbour.test', found: { provider: 'fastmail', caldav: true, carddav: true } };
const mailOnly: Choices = { ...EMPTY_CHOICES, mail: 'other', address: 'mila@example.org', found: { provider: '', caldav: false, carddav: false } };

describe('steps', () => {
  it('go in the seed order and stop at the end', () => {
    expect(STEPS).toEqual(['welcome', 'email', 'calendar', 'contacts', 'sign-in', 'done']);
    expect(nextStep('welcome')).toBe('email');
    expect(nextStep('sign-in')).toBe('done');
    expect(nextStep('done')).toBe('done');
    expect(previousStep('calendar')).toBe('email');
    expect(previousStep('welcome')).toBe('welcome');
  });

  it('count five in the progress bar, Done sharing the fifth', () => {
    expect(STEPS.map(progressOf)).toEqual([1, 2, 3, 4, 5, 5]);
  });

  it('need a mail provider, and a found address for Something else', () => {
    expect(canContinue('email', EMPTY_CHOICES)).toBe(false);
    expect(canContinue('email', outlook)).toBe(true);
    expect(canContinue('email', { ...EMPTY_CHOICES, mail: 'other' })).toBe(false);
    expect(canContinue('email', fastmail)).toBe(true);
    expect(canContinue('contacts', EMPTY_CHOICES)).toBe(false);
    expect(canContinue('calendar', EMPTY_CHOICES)).toBe(true);
  });
});

describe('the choices offered', () => {
  it('list Gmail for mail but disabled, with the words "comes later"', () => {
    const gmail = MAIL_OPTIONS.find((o) => o.id === 'gmail');
    expect(gmail?.disabled).toMatch(/comes later/);
    expect(MAIL_OPTIONS.filter((o) => o.disabled).map((o) => o.id)).toEqual(['gmail']);
  });

  it('suggest the account just picked for mail as Likely', () => {
    const options = calendarOptions(outlook);
    expect(options.map((o) => o.id)).toEqual(['same', 'harbour', 'another', 'link']);
    expect(options[0]).toMatchObject({ title: 'The same Outlook account', likely: true });
    expect(options.slice(1).every((o) => !o.likely)).toBe(true);
    expect(defaultCalendar(outlook)).toEqual(['same']);
  });

  it('offer the provider’s calendar only when it has one', () => {
    expect(calendarOptions(fastmail)[0]).toMatchObject({ id: 'same', title: 'The same Fastmail account' });
    expect(calendarOptions(mailOnly).map((o) => o.id)).toEqual(['harbour', 'another', 'link']);
    expect(defaultCalendar(mailOnly)).toEqual(['harbour']);
  });

  it('take several calendars and drop one that is ticked again', () => {
    expect(toggleCalendar(['same'], 'link')).toEqual(['same', 'link']);
    expect(toggleCalendar(['same', 'link'], 'same')).toEqual(['link']);
  });

  it('offer keep and move only where the provider has contacts', () => {
    expect(contactsOptions(outlook).map((o) => o.id)).toEqual(['keep', 'move', 'fresh']);
    expect(contactsOptions(outlook)[1]).toMatchObject({ title: 'Move them into Harbour', sub: 'Copied once from Outlook, then kept here' });
    expect(contactsOptions(mailOnly).map((o) => o.id)).toEqual(['fresh']);
    expect(defaultContacts(outlook)).toBe('keep');
    expect(defaultContacts(mailOnly)).toBe('fresh');
  });
});

describe('the sign-ins the choices need', () => {
  it('are one Microsoft sign-in for mail, calendar and the moved contacts', () => {
    const list = tasks({ ...outlook, calendar: ['same'], contacts: 'move' });
    expect(list).toEqual([{ id: 'primary', kind: 'microsoft', purpose: { calendar: true, contacts: 'move', mail: true, returnTo: '/onboarding' } }]);
  });

  it('leave the calendar out of the purpose when it starts in Harbour', () => {
    const list = tasks({ ...outlook, calendar: ['harbour'], contacts: 'fresh' });
    expect(list[0]).toMatchObject({ kind: 'microsoft', purpose: { calendar: false, contacts: 'none', mail: true } });
  });

  it('use iCloud’s app password and the CalDAV server discovery found', () => {
    expect(providerOf({ ...EMPTY_CHOICES, mail: 'icloud' })).toBe('icloud');
    expect(tasks({ ...fastmail, calendar: ['same'], contacts: 'keep' })[0]).toMatchObject({ kind: 'caldav', purpose: { calendar: true, contacts: 'keep', mail: true } });
  });

  it('are mail only for an address with no calendar server', () => {
    expect(tasks({ ...mailOnly, calendar: ['harbour'], contacts: 'fresh' })).toEqual([{ id: 'mail', kind: 'mail-only' }]);
  });

  it('add another account and a calendar link after the first, one at a time', () => {
    const choices: Choices = { ...outlook, calendar: ['same', 'another', 'link'], contacts: 'keep' };
    expect(tasks(choices).map((t) => t.id)).toEqual(['primary', 'another', 'link']);
    expect(pendingTask(choices)?.id).toBe('primary');
    expect(pendingTask({ ...choices, finished: ['primary'] })?.id).toBe('another');
    expect(pendingTask({ ...choices, finished: ['primary', 'another', 'link'] })).toBeNull();
  });

  it('say what a part that failed means', () => {
    expect(flowErrorWords('mail')).toMatch(/mail account did not sign in/);
    expect(flowErrorWords('nothing-known')).toMatch(/went wrong/);
  });
});

describe('saved progress', () => {
  it('resumes at its step while in progress or put off, and at the start otherwise', () => {
    expect(resumeStep({ step: 'contacts', status: 'in-progress', choices: {} })).toBe('contacts');
    expect(resumeStep({ step: 'contacts', status: 'later', choices: {} })).toBe('contacts');
    expect(resumeStep({ step: 'contacts', status: 'done', choices: {} })).toBe('welcome');
    expect(resumeStep({ step: 'nonsense', status: 'in-progress', choices: {} })).toBe('welcome');
    expect(resumeStep(null)).toBe('welcome');
  });

  it('keeps only choices it knows, and never Gmail for mail', () => {
    const saved = choicesFrom({ mail: 'gmail', calendar: ['same', 'bogus'], contacts: 'move', level: 'everything', finished: ['primary', 4], found: { provider: 'fastmail', caldav: true }, extra: 1 });
    expect(saved).toMatchObject({ mail: null, calendar: ['same'], contacts: 'move', level: 'everything', finished: ['primary'], found: { provider: 'fastmail', caldav: true, carddav: false } });
    expect(choicesFrom({})).toEqual(EMPTY_CHOICES);
  });
});
