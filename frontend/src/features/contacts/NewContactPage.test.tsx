/**
 * @file NewContactPage.test.tsx
 * @description New contact opens as a person with First name, Last name, phone and e-mail fields (each with its kind), and creating a person typed by hand sends them; on a phone the form, Suggestions (the people who wrote to the family) and Import are tabs, and using a suggestion fills the paste box and goes back to the form. The API and the router are stood in for.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ContactBook } from '@/api/contactsTypes';

const mobile = vi.hoisted(() => ({ on: false }));
vi.mock('@frameer/shell/useShellMode', () => ({ useIsMobile: () => mobile.on }));
vi.mock('@frameer/shell/parts', async (original) => ({ ...(await original<object>()), StageCrumb: () => null, useStageTools: () => undefined }));
const push = vi.hoisted(() => vi.fn());
vi.mock('@tanstack/react-router', () => ({ useRouter: () => ({ history: { push } }) }));
const api = vi.hoisted(() => ({ createCard: vi.fn(async () => ({ id: 'new1' })), createHome: vi.fn(), parseText: vi.fn(async () => ({ kind: 'none', knowsVia: [], spans: [], matches: [] })) }));
vi.mock('@/api/contactsApi', () => api);
vi.mock('@/api/composeApi', () => ({ listUnknownSenders: vi.fn(async () => [{ name: 'Ben Coach', address: 'ben@club.example', messages: 3 }]) }));
vi.mock('@/sync/dav/contactsOperations', () => ({ refreshBook: vi.fn(async () => 0) }));
vi.mock('@/stores/householdStore', () => ({ useHouseholdStore: (pick: (s: unknown) => unknown) => pick({ household: { people: [] } }), selectPeople: (s: { household: { people: unknown[] } }) => s.household.people }));

import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useContactsStore } from '@/stores/contactsStore';
import { NewContactPage } from './NewContactPage';

registerHarbourIcons();

const book: ContactBook = { id: 'b1', slug: 'family-book', name: 'Family book', family: true, readOnly: false, modseq: 1, ruleEpoch: 1, davPath: '', counts: { people: 0, homes: 0, unfiled: 0 }, folders: [{ id: 'f1', name: 'School', icon: 'folder', order: 1, people: 0, homes: 0 }] } as unknown as ContactBook;

beforeEach(() => {
  vi.clearAllMocks();
  mobile.on = false;
  useContactsStore.setState({ books: [book], cards: [], view: { book: 'b1', folder: 'f1' } });
});

describe('New contact', () => {
  it('opens as a person with name parts, a phone and an e-mail field, and creates what was typed', async () => {
    // The phone has Create under the form (a desktop has it in the docked bar).
    mobile.on = true;
    render(<NewContactPage />);
    expect(screen.getByRole('button', { name: 'A person' })).toHaveAttribute('aria-pressed', 'true');
    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), { target: { value: 'Benali Fatima' } });
    fireEvent.change(screen.getByLabelText('First name'), { target: { value: 'Fatima' } });
    fireEvent.change(screen.getByLabelText('Last name'), { target: { value: 'Benali' } });
    expect(screen.getByRole('textbox', { name: 'Name' })).toHaveValue('Fatima Benali');
    fireEvent.change(screen.getByLabelText('phone number'), { target: { value: '06 1234 5678' } });
    fireEvent.change(screen.getByLabelText('e-mail address'), { target: { value: 'fatima@example.org' } });
    expect(screen.getByRole('combobox', { name: 'Kind of phone number' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Create Fatima Benali' }));
    await waitFor(() => expect(api.createCard).toHaveBeenCalled());
    expect(api.createCard).toHaveBeenCalledWith('b1', 'f1', { kind: 'individual', name: { full: 'Fatima Benali', given: 'Fatima', family: 'Benali' }, phones: [{ value: '06 1234 5678' }], emails: [{ value: 'fatima@example.org' }] });
  });

  it('has the form, Suggestions and Import as tabs on a phone', async () => {
    mobile.on = true;
    render(<NewContactPage />);
    expect(screen.getByRole('tab', { name: 'Person' })).toHaveAttribute('aria-selected', 'true');
    fireEvent.click(screen.getByRole('tab', { name: 'Import' }));
    expect(screen.getByLabelText('A vCard (.vcf) or CSV file')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('tab', { name: 'Suggestions' }));
    fireEvent.click(await screen.findByRole('button', { name: /Ben Coach/ }));
    expect(screen.getByRole('tab', { name: 'Person' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('textbox', { name: /Paste a signature/ })).toHaveValue('Ben Coach ben@club.example');
  });
});
