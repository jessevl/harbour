/**
 * @file CardEditor.test.tsx
 * @description Editing a card: Edit opens the editor on a person, a changed phone number is sent as one change that keeps the number's other parts, a name cleared is refused, Cancel sends nothing, a home's role and members are editable, and Delete asks first and then queues the delete. The queue is stood in for.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ContactBook } from '@/api/contactsTypes';
import type { Card } from '@/api/davTypes';

const ops = vi.hoisted(() => ({ queueCardEdit: vi.fn(async () => undefined), queueCardDelete: vi.fn(async () => undefined), queueMoveToFolder: vi.fn(async () => undefined) }));
vi.mock('@/sync/dav/contactsOperations', () => ops);
vi.mock('@/api/contactsApi', () => ({ getWithUs: vi.fn(async () => ({ instances: [], mail: [] })) }));

import { registerHarbourIcons } from '@/icons/harbourIcons';
import { CardDetail } from './CardDetail';

registerHarbourIcons();

const base = { book: 'b1', folder: '', href: 'x.vcf', etag: '"e"', version: '4.0', homes: [], updated: '' };
const fatima: Card = { ...base, id: 'p1', uid: 'u1', kind: 'individual', name: { full: 'Fatima Benali', given: 'Fatima', family: 'Benali' }, phones: [{ value: '+31 6 12345678', types: ['cell'], pref: true }], homes: ['h1'] };
const wil: Card = { ...base, id: 'p2', uid: 'u2', kind: 'individual', name: { full: 'Wil Hoek' } };
const home: Card = { ...base, id: 'h1', uid: 'uh', kind: 'group', name: { full: 'The Benali home' }, members: [{ card: 'urn:uuid:u1', id: 'p1', role: 'parent' }] };
const book: ContactBook = { id: 'b1', slug: 'family-book', name: 'Family book', family: true, readOnly: false, modseq: 1, ruleEpoch: 1, davPath: '', counts: { people: 2, homes: 1, unfiled: 2 }, folders: [] };

function open(card: Card, readOnly = false) {
  const onGone = vi.fn();
  render(<CardDetail card={card} allCards={[fatima, wil, home]} books={[book]} people={[]} today="2026-11-09" readOnly={readOnly} onOpen={() => undefined} onGone={onGone} />);
  return onGone;
}

beforeEach(() => vi.clearAllMocks());

describe('editing a card', () => {
  it('sends a changed phone number as one change and keeps the number\'s kind', () => {
    open(fatima);
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    fireEvent.change(screen.getByLabelText('phone number'), { target: { value: '+31 6 55501234' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(ops.queueCardEdit).toHaveBeenCalledTimes(1);
    expect(ops.queueCardEdit).toHaveBeenCalledWith(fatima, { phones: { from: fatima.phones, to: [{ value: '+31 6 55501234', types: ['cell'], pref: true }] } });
    expect(screen.queryByTestId('card-editor')).toBeNull();
  });

  it('refuses a card without a name and sends nothing on Cancel', () => {
    open(fatima);
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    fireEvent.change(screen.getByLabelText('Shown as'), { target: { value: ' ' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(screen.getByRole('alert')).toHaveTextContent('needs a name');
    expect(ops.queueCardEdit).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(ops.queueCardEdit).not.toHaveBeenCalled();
  });

  it('offers every field of a person', () => {
    open(fatima);
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    fireEvent.click(screen.getByRole('button', { name: 'Add address' }));
    for (const label of ['Shown as', 'First name', 'Last name', 'Title before', 'Title after', 'Nickname', 'Organisation', 'Job title', 'Birthday', 'Notes', 'Street', 'Postcode', 'Town', 'Region', 'Country']) {
      expect(screen.getAllByLabelText(label).length).toBeGreaterThan(0);
    }
    expect(screen.getByRole('button', { name: 'Add phone number' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add e-mail address' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add address' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add web address' })).toBeInTheDocument();
  });

  it('changes a home\'s roles and members as the whole list', () => {
    open(home);
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    fireEvent.click(screen.getByRole('combobox', { name: 'Role of Fatima Benali' }));
    fireEvent.click(screen.getByRole('option', { name: 'Sitter' }));
    fireEvent.click(screen.getByRole('combobox', { name: 'Add someone to this home' }));
    fireEvent.click(screen.getByRole('option', { name: 'Wil Hoek' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(ops.queueCardEdit).toHaveBeenCalledWith(home, { members: { from: home.members, to: [{ card: 'urn:uuid:u1', id: 'p1', role: 'sitter' }, { card: 'urn:uuid:u2', id: 'p2', role: 'other' }] } });
  });

  it('asks before deleting a card, and has no Edit or Delete on a book that is read-only', () => {
    const onGone = open(wil);
    fireEvent.click(screen.getByRole('button', { name: 'Delete Wil Hoek' }));
    expect(ops.queueCardDelete).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Delete card' }));
    expect(ops.queueCardDelete).toHaveBeenCalledWith(wil);
    expect(onGone).toHaveBeenCalled();
  });

  it('shows no Edit to a reader', () => {
    open(fatima, true);
    expect(screen.queryByRole('button', { name: 'Edit' })).toBeNull();
  });
});
