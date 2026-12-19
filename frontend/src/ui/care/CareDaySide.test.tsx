/**
 * @file CareDaySide.test.tsx
 * @description The calendar's care day hands Swap this day and Call in sick to the page as forms (`onForm`) instead of opening dialogs, and does the same when the care item's menu asked for the sick form; the day's details read "Who?" for an open leg; a day that could not be loaded says so with Try again.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CareBlock, CareWeek } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useCareIntentStore } from '@/stores/careIntentStore';
import { useCareStore } from '@/stores/careStore';
import { CareDaySide } from './CareDaySide';

vi.mock('@/pictures', () => ({ SectionPicture: () => <span /> }));
vi.mock('@frameer/shell/AppLink', () => ({ AppLink: ({ children }: { children: React.ReactNode }) => <a href="/settings/care-plan">{children}</a> }));

const key = '2026-11-11/nina/0800';
const block = { key, child: 'nina', rule: 'r1', kind: 'day', people: [], from: '08:00', to: '18:00', place: null, where: '', label: '' } as unknown as CareBlock;
const week = { from: '2026-11-09', to: '2026-11-16', version: 'v', children: [{ id: 'nina', name: 'Nina' }], days: [{ date: '2026-11-11', blocks: [block], handoffs: [], helpers: [] }] } as unknown as CareWeek;
const people: Person[] = [{ id: 'j', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' }];

beforeEach(() => {
  registerHarbourIcons();
  useCareIntentStore.getState().clear();
  useCareStore.setState({ weeks: { '2026-11-09': week }, day: null, dayFailed: false, places: [], select: () => undefined } as never);
});

describe('CareDaySide', () => {
  it('opens Swap and sick as forms of the page', () => {
    const onForm = vi.fn();
    render(<CareDaySide block={key} people={people} canEdit events={[]} onOpenEvent={() => undefined} onForm={onForm} />);
    fireEvent.click(screen.getByRole('button', { name: 'Swap this day' }));
    expect(onForm).toHaveBeenCalledWith(expect.objectContaining({ kind: 'swap', date: '2026-11-11', childName: 'Nina', days: ['2026-11-11'] }));
    fireEvent.click(screen.getByRole('button', { name: 'Call in sick' }));
    expect(onForm).toHaveBeenLastCalledWith(expect.objectContaining({ kind: 'sick', child: 'nina', date: '2026-11-11' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('opens the sick form once when the menu asked for it', () => {
    useCareIntentStore.setState({ intent: { kind: 'sick', block: key } } as never);
    const onForm = vi.fn();
    render(<CareDaySide block={key} people={people} canEdit events={[]} onOpenEvent={() => undefined} onForm={onForm} />);
    expect(onForm).toHaveBeenCalledTimes(1);
    expect(onForm).toHaveBeenCalledWith(expect.objectContaining({ kind: 'sick', child: 'nina' }));
    expect(useCareIntentStore.getState().intent).toBeNull();
  });

  it('reads an open leg as Who?', () => {
    const day = { date: '2026-11-11', blocks: [block], handoffs: [], helpers: [], panel: { [key]: { drop: { time: '08:00', by: 'j' }, pick: { time: '18:00', by: null } } } };
    useCareStore.setState({ day } as never);
    render(<CareDaySide block={key} people={people} canEdit events={[]} onOpenEvent={() => undefined} onForm={vi.fn()} />);
    expect(screen.getByText('Jelle 08:00')).toBeInTheDocument();
    expect(screen.getByText('Who?')).toBeInTheDocument();
    expect(screen.queryByText(/Nobody yet/)).toBeNull();
  });

  it('says a day that could not be loaded, with Try again', () => {
    const retryDay = vi.fn();
    useCareStore.setState({ dayFailed: true, retryDay } as never);
    render(<CareDaySide block={key} people={people} canEdit events={[]} onOpenEvent={() => undefined} onForm={vi.fn()} />);
    expect(screen.queryByText('Loading the day…')).toBeNull();
    expect(screen.getByRole('alert')).toHaveTextContent('The day could not be loaded.');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(retryDay).toHaveBeenCalled();
  });
});
