/**
 * @file ImportCalendarDialog.test.tsx
 * @description Import a calendar file: choosing a file shows its events not yet over (past ones only after "Show past events too"), nothing is added until Add, the picks go into the person's own calendar by default (Family is offered to adults), the toast has Undo, which takes back what the import made, more than 300 ticked are not sent, and a file the server refuses says why.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { ClientResponseError } from 'pocketbase';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Person } from '@/api';
import type { CalCollection } from '@/api/davTypes';
import { ImportCalendarDialog } from './ImportCalendarDialog';

const mocks = vi.hoisted(() => ({ role: 'adult', preview: vi.fn(), importFile: vi.fn(), undo: vi.fn(), toastWithAction: vi.fn(), toastSuccess: vi.fn() }));
vi.mock('@frameer/shell/useShellMode', () => ({ useIsMobile: () => false }));
vi.mock('@frameer/components', async () => {
  const actual = await vi.importActual<typeof import('@frameer/components')>('@frameer/components');
  return { ...actual, toastSuccess: mocks.toastSuccess, toastError: vi.fn(), toastWithAction: mocks.toastWithAction };
});
vi.mock('@/stores/mePerson', () => ({
  useMePerson: (): Person => ({ id: 'jelle', name: 'Jelle', initial: 'J', hue: 'blue', role: mocks.role as Person['role'], admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' }),
}));
const cal = (id: string, slug: string, owner: string): CalCollection => ({ id, kind: 'calendar', slug, name: slug, hue: 'blue', description: '', owner, family: owner === '', source: 'local', computed: '', component: 'VEVENT', work: false, leaveOut: false, readOnly: false, level: 'everything', order: 0, davPath: '', modseq: 0, ruleEpoch: 0 });
vi.mock('@/api/calendarApi', () => ({ getCollections: vi.fn(async () => [cal('fam', 'family', ''), cal('mine', 'personal', 'jelle')]) }));
vi.mock('@/api/calendarImportApi', () => ({ previewCalendarFile: mocks.preview, importCalendarFile: mocks.importFile, undoCalendarImport: mocks.undo }));
vi.mock('@/sync/dav/windows', () => ({ refetchOpenWindows: vi.fn(async () => undefined) }));

const file = new File(['BEGIN:VCALENDAR'], 'season.ics', { type: 'text/calendar' });
const event = (uid: string, summary: string, start: string, known = false) => ({ uid, summary, start, end: null, allDay: start.length === 10, location: '', rrule: null, known });

beforeEach(() => {
  vi.clearAllMocks();
  mocks.role = 'adult';
  mocks.preview.mockResolvedValue({ name: 'VV Parkland', events: [event('t', 'Training', '2026-11-11T16:45:00'), event('m', 'Tournament', '2026-11-21', true)], past: [event('k', 'Kick-off', '2026-09-01')], leftOut: 0, pastLeftOut: 0 });
  mocks.importFile.mockResolvedValue({ objects: [{ id: 'o1', etag: 'e1', collection: 'mine', created: true }], added: 1, updated: 0 });
  mocks.undo.mockResolvedValue(undefined);
});

async function chooseFile() {
  render(<ImportCalendarDialog onClose={vi.fn()} />);
  fireEvent.change(screen.getByLabelText('Calendar file'), { target: { files: [file] } });
  await screen.findByText(/VV Parkland · 2 events not yet over/);
}

describe('ImportCalendarDialog', () => {
  it('lists the events not yet over, and the past ones only on request', async () => {
    await chooseFile();
    expect(mocks.preview).toHaveBeenCalledWith(file);
    expect(screen.getByRole('checkbox', { name: /Training/ })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: /Tournament/ })).not.toBeChecked();
    expect(screen.queryByRole('checkbox', { name: /Kick-off/ })).toBeNull();
    fireEvent.click(screen.getByRole('checkbox', { name: 'Show past events too (1)' }));
    expect(screen.getByRole('checkbox', { name: /Kick-off/ })).not.toBeChecked();
    expect(mocks.importFile).not.toHaveBeenCalled();
  });

  it('adds the picks to your own calendar, with Undo', async () => {
    await chooseFile();
    await screen.findByRole('button', { name: 'Add 1 event' });
    fireEvent.click(screen.getByRole('button', { name: 'Add 1 event' }));
    await waitFor(() => expect(mocks.importFile).toHaveBeenCalledWith(file, 'mine', ['t']));
    await waitFor(() => expect(mocks.toastWithAction).toHaveBeenCalled());
    const [words, action] = mocks.toastWithAction.mock.calls[0] as [string, { label: string; onClick: () => void }];
    expect(words).toBe('Added 1 event');
    action.onClick();
    expect(mocks.undo).toHaveBeenCalledWith([{ id: 'o1', etag: 'e1', collection: 'mine', created: true }]);
  });

  it('adds at most 300 events at a time', async () => {
    const many = Array.from({ length: 301 }, (_, i) => event(`e${i}`, `Match ${i}`, '2026-11-20'));
    mocks.preview.mockResolvedValue({ name: 'League', events: many, past: [], leftOut: 0, pastLeftOut: 0 });
    render(<ImportCalendarDialog onClose={vi.fn()} />);
    fireEvent.change(screen.getByLabelText('Calendar file'), { target: { files: [file] } });
    fireEvent.click(await screen.findByRole('button', { name: 'Add 301 events' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Add at most 300 events at a time');
    expect(mocks.importFile).not.toHaveBeenCalled();
  });

  it('says why the server refused the file', async () => {
    mocks.preview.mockRejectedValue(new ClientResponseError({ status: 422, response: { message: 'This is not a calendar file. Choose an .ics file.', data: {} } }));
    render(<ImportCalendarDialog onClose={vi.fn()} />);
    fireEvent.change(screen.getByLabelText('Calendar file'), { target: { files: [file] } });
    expect(await screen.findByRole('alert')).toHaveTextContent('This is not a calendar file. Choose an .ics file.');
  });
});
