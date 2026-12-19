/**
 * @file steps.test.tsx
 * @description The onboarding cards: Gmail is listed for mail but cannot be picked and says it comes later; Outlook and Work or school wait for the admin while Microsoft is not set up, with who to ask, and the admin gets a way to set it up; the welcome card of the household's first admin says they set it up; "Something else" opened again from a failed mail sign-in shows the address screen; the calendar step ticks the account just picked and marks it Likely; "I don't use a calendar" and "I'll do this later" are on the card; Done shows "Moving 214 of 312" while the move runs and keeps a failed mail account out of the ticks.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Person } from '@/api';
import type { Connector } from '@/api/connectorsTypes';
import { ALL_PROVIDERS, EMPTY_CHOICES, type Choices } from '../onboardingState';
import { CalendarStep } from './CalendarStep';
import { DoneStep } from './DoneStep';
import { EmailStep } from './EmailStep';
import { WelcomeStep } from './WelcomeStep';

const api = vi.hoisted(() => ({ connectors: [] as unknown[], patch: vi.fn(() => Promise.resolve({})) }));

vi.mock('@/pictures', () => ({ SectionPicture: () => <span /> }));
vi.mock('@/brand/HarbourMark', () => ({ HarbourMark: () => <span /> }));
vi.mock('@/api/onboardingApi', () => ({ lookUpAddress: vi.fn(() => new Promise(() => undefined)) }));
vi.mock('@/api/connectorsApi', () => ({
  listConnectors: () => Promise.resolve(api.connectors),
  patchConnector: api.patch,
  subscribeConnectors: () => () => undefined,
}));

const outlook: Choices = { ...EMPTY_CHOICES, mail: 'outlook', calendar: ['same'], contacts: 'move' };

const person = (id: string, name: string, admin: boolean): Person => ({ id, name, initial: name.charAt(0), hue: 'blue', role: 'adult', admin, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const jelle = person('p0', 'Jelle', true);
const mila = person('p1', 'Mila', false);

function connector(over: Partial<Connector>): Connector {
  return {
    id: 'c1', user: 'p1', provider: 'microsoft', label: 'Outlook.com', state: 'ok', stateWords: '', permissions: { calendar: 'write', contacts: 'read', mail: true }, full: true, account: 'mila@outlook.com', since: '',
    lastSyncAt: '', lastChangeAt: '', copyMode: 'copy', newEventsTo: 'family', familyLevel: 'titles', schedule: { every: '30m', during: 'always' }, mailAccount: 'a1', feed: null, moving: null,
    collections: [{ id: 'k1', kind: 'calendar', name: 'Calendar', remoteName: 'Calendar', selected: true, reachable: true, gone: false, count: 3 }, { id: 'k2', kind: 'calendar', name: 'Birthdays', remoteName: 'Birthdays', selected: true, reachable: true, gone: false, count: 1 }],
    ...over,
  };
}

beforeEach(() => {
  api.connectors = [];
  api.patch.mockClear();
});

describe('the mail step', () => {
  const props = { choices: EMPTY_CHOICES, providers: ALL_PROVIDERS, me: mila, admin: jelle, atAddress: false, password: '', onPassword: vi.fn(), onFound: vi.fn(), onNext: vi.fn(), onBack: vi.fn(), onLater: vi.fn(), onServer: vi.fn(), onSetUp: vi.fn() };

  it('lists Gmail but does not pick it, and says it comes later', () => {
    const onPick = vi.fn();
    render(<EmailStep {...props} onPick={onPick} />);
    const gmail = screen.getByRole('button', { name: /^Gmail/ });
    expect(gmail).toHaveAttribute('aria-disabled', 'true');
    fireEvent.click(gmail);
    expect(onPick).not.toHaveBeenCalled();
    expect(screen.getAllByText(/comes later/i).length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole('button', { name: /^Outlook or Hotmail/ }));
    expect(onPick).toHaveBeenCalledWith('outlook');
  });

  it('keeps Continue off until a provider is picked, and has the later button', () => {
    render(<EmailStep {...props} onPick={vi.fn()} />);
    expect(screen.getByRole('button', { name: 'Continue' })).toBeDisabled();
    fireEvent.click(screen.getByRole('button', { name: /do this later/ }));
    expect(props.onLater).toHaveBeenCalled();
  });

  it('says Outlook and Work or school need the admin first while Microsoft is not set up, and whom to ask', () => {
    const onPick = vi.fn();
    render(<EmailStep {...props} providers={{ microsoft: false, google: true }} onPick={onPick} />);
    for (const name of [/^Outlook or Hotmail/, /^Work or school/]) {
      const tile = screen.getByRole('button', { name });
      expect(tile).toHaveAttribute('aria-disabled', 'true');
      expect(tile).toHaveTextContent('Needs your admin first');
      fireEvent.click(tile);
    }
    expect(onPick).not.toHaveBeenCalled();
    expect(screen.getByText(/ask Jelle to add Microsoft under Settings › Connectors/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Set up Microsoft/ })).toBeNull();
    // iCloud and Something else still work.
    fireEvent.click(screen.getByRole('button', { name: /^iCloud Mail/ }));
    expect(onPick).toHaveBeenCalledWith('icloud');
  });

  it('offers the admin one way to set Microsoft up', () => {
    render(<EmailStep {...props} me={jelle} providers={{ microsoft: false, google: false }} onPick={vi.fn()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Set up Microsoft now' }));
    expect(props.onSetUp).toHaveBeenCalled();
  });

  it('keeps Continue off for a saved Outlook that now waits for the admin', () => {
    render(<EmailStep {...props} choices={{ ...EMPTY_CHOICES, mail: 'outlook' }} providers={{ microsoft: false, google: true }} onPick={vi.fn()} />);
    expect(screen.getByRole('button', { name: 'Continue' })).toBeDisabled();
  });

  it('opens at the address screen when sent back to change the address', () => {
    render(<EmailStep {...props} choices={{ ...EMPTY_CHOICES, mail: 'other', address: 'mila@example.org' }} atAddress onPick={vi.fn()} />);
    expect(screen.getByRole('heading', { level: 1, name: 'What’s your email address?' })).toBeInTheDocument();
    expect(screen.getByLabelText('Email address')).toHaveValue('mila@example.org');
  });
});

describe('the welcome card', () => {
  it('names the admin for everyone else', () => {
    render(<WelcomeStep me={mila} admin={jelle} onNext={vi.fn()} onLater={vi.fn()} />);
    expect(screen.getByText(/^Jelle set up Harbour for your family/)).toBeInTheDocument();
  });

  it('tells the admin who set the household up that they did', () => {
    render(<WelcomeStep me={jelle} admin={jelle} onNext={vi.fn()} onLater={vi.fn()} />);
    expect(screen.getByRole('heading', { level: 1, name: 'Welcome, Jelle.' })).toBeInTheDocument();
    expect(screen.getByText(/^You set up Harbour for your family/)).toBeInTheDocument();
  });
});

describe('the calendar step', () => {
  it('marks the account just picked Likely and takes "I don’t use a calendar"', () => {
    const onNone = vi.fn();
    render(<CalendarStep choices={outlook} providers={ALL_PROVIDERS} onChange={vi.fn()} onNext={vi.fn()} onNone={onNone} onBack={vi.fn()} onLater={vi.fn()} />);
    const same = screen.getByRole('checkbox', { name: /The same Outlook account/ });
    expect(same).toBeChecked();
    expect(same).toHaveTextContent('Likely');
    fireEvent.click(screen.getByRole('button', { name: /don.t use a calendar/ }));
    expect(onNone).toHaveBeenCalled();
  });

  it('says Google waits for the admin under "Google or iCloud"', () => {
    render(<CalendarStep choices={outlook} providers={{ microsoft: true, google: false }} onChange={vi.fn()} onNext={vi.fn()} onNone={vi.fn()} onBack={vi.fn()} onLater={vi.fn()} />);
    expect(screen.getByRole('checkbox', { name: /Google or iCloud/ })).toHaveTextContent('Google needs your admin first');
  });
});

describe('the done step', () => {
  it('shows the move as it runs, and saves what the family sees', async () => {
    api.connectors = [connector({ moving: { job: 'j1', done: 214, total: 312 } })];
    render(<DoneStep personId="p1" choices={outlook} onLevel={vi.fn()} onOpen={vi.fn()} onPhone={vi.fn()} />);
    expect(await screen.findByText('Moving 214 of 312')).toBeInTheDocument();
    expect(screen.getByText('Outlook.com, 2 calendars')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('radio', { name: 'Everything' }));
    expect(api.patch).toHaveBeenCalledWith('c1', { familyLevel: 'everything' });
  });

  it('saves the family level on the calendar just connected only, and leaves the others', async () => {
    api.connectors = [connector({ id: 'old', since: '2026-03-01T09:00:00+01:00', familyLevel: 'busy' }), connector({ id: 'new', label: 'Work', provider: 'caldav', since: '2026-11-04T10:00:00+01:00' })];
    render(<DoneStep personId="p1" choices={outlook} onLevel={vi.fn()} onOpen={vi.fn()} onPhone={vi.fn()} />);
    fireEvent.click(await screen.findByRole('radio', { name: 'Everything' }));
    expect(api.patch).toHaveBeenCalledTimes(1);
    expect(api.patch).toHaveBeenCalledWith('new', { familyLevel: 'everything' });
  });

  it('says a mail account that did not sign in needs another look', async () => {
    api.connectors = [connector({ permissions: { calendar: 'write', contacts: 'read', mail: false } })];
    render(<DoneStep personId="p1" choices={{ ...outlook, problems: { primary: 'mail' } }} onLevel={vi.fn()} onOpen={vi.fn()} onPhone={vi.fn()} />);
    expect(await screen.findByText('Needs another look')).toBeInTheDocument();
  });
});
