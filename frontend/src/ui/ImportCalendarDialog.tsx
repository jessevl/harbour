/**
 * @file ImportCalendarDialog.tsx
 * @description Import a calendar file (an `.ics` downloaded from Google, a club's season): choose the file, see its events not yet over (and, with "Show past events too", the past ones), tick the ones to add, choose the calendar (your own, or the Family calendar for adults) and add them. The server reads the file the way it reads one that came by mail, so each event is kept as the file wrote it (repeats, time zones, overrides) and an event already in a calendar is updated rather than doubled. A toast says what was added, with Undo, which takes back the events the import made (not those it updated) unless one changed since. Nothing is added until Add.
 * Used by: CalendarPane ("Import a calendar file") and Settings › Calendars from links. It lives in ui because two features open it.
 */
import { useEffect, useMemo, useState } from 'react';
import { AdaptiveDialog, toastError, toastSuccess, toastWithAction } from '@frameer/components';
import { getCollections } from '@/api/calendarApi';
import { importCalendarFile, previewCalendarFile, undoCalendarImport, type ImportPreview, type ImportResult } from '@/api/calendarImportApi';
import type { CalCollection } from '@/api/davTypes';
import { icsPicksOf } from '@/lib/mailFindings';
import { importChoices, importedWords } from '@/lib/calendarImport';
import { requestErrorMessage } from '@/stores/authStore';
import { useMePerson } from '@/stores/mePerson';
import { refetchOpenWindows } from '@/sync/dav/windows';
import { QUIET_BUTTON } from './connect/buttons';
import { IcsPickList } from './IcsPickList';

/** The most events one import adds, as the server holds (the mail's calendar-file finding has the same cap). */
const MAX_PICKS = 300;

/** The dialog's words for the fields the server may refuse. */
const FIELDS = { fields: { file: 'Choose a calendar file.', picks: 'Pick the events to add again.' } };

/** Takes back what an import made, and says so when it cannot. */
function undo(result: ImportResult): void {
  undoCalendarImport(result.objects)
    .then(() => refetchOpenWindows())
    .catch((error: unknown) => toastError(requestErrorMessage(error, 'Could not take the import back.')));
}

export function ImportCalendarDialog({ onClose }: { onClose: () => void }) {
  const me = useMePerson();
  const [collections, setCollections] = useState<CalCollection[] | null>(null);
  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [reading, setReading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [showPast, setShowPast] = useState(false);
  const [message, setMessage] = useState('');
  /** A new file starts a new pick list. */
  const [round, setRound] = useState(0);

  useEffect(() => {
    let live = true;
    getCollections()
      .then((all) => live && setCollections(all))
      .catch(() => live && setCollections([]));
    return () => {
      live = false;
    };
  }, []);

  const calendars = useMemo(() => importChoices(collections ?? [], me?.id ?? '', me?.role === 'adult'), [collections, me?.id, me?.role]);
  const picks = useMemo(() => (preview ? [...(showPast ? icsPicksOf(preview.past, false) : []), ...icsPicksOf(preview.events)] : []), [preview, showPast]);

  const choose = async (next: File | null) => {
    setFile(next);
    setPreview(null);
    setMessage('');
    setShowPast(false);
    setRound((n) => n + 1);
    if (!next) return;
    setReading(true);
    try {
      setPreview(await previewCalendarFile(next));
    } catch (error) {
      setMessage(requestErrorMessage(error, 'That file could not be read.', FIELDS));
    } finally {
      setReading(false);
    }
  };

  const add = async (uids: string[], calendar: string) => {
    if (!file) return;
    if (uids.length > MAX_PICKS) {
      setMessage(`Add at most ${MAX_PICKS} events at a time: untick some, and add the rest afterwards.`);
      return;
    }
    setBusy(true);
    setMessage('');
    try {
      const result = await importCalendarFile(file, calendar, uids);
      void refetchOpenWindows();
      // Undo takes back what the import made; an import that only updated events has nothing to take back.
      if (result.added > 0) toastWithAction(importedWords(result), { label: 'Undo', onClick: () => undo(result) }, { variant: 'tinted' });
      else toastSuccess(importedWords(result));
      onClose();
    } catch (error) {
      setMessage(requestErrorMessage(error, 'The events could not be added.', FIELDS));
    } finally {
      setBusy(false);
    }
  };

  const empty = preview !== null && preview.events.length === 0 && preview.past.length === 0;
  return (
    <AdaptiveDialog onClose={onClose} title="Import a calendar file" size="lg">
      <div className="space-y-4" data-testid="import-calendar">
        <p className="text-[13.5px] leading-[1.5] text-[var(--ink-2)]">
          Choose an .ics file, such as a calendar downloaded from Google or a club’s season. You pick which events to add; each is kept as the file has it, and an event already in your calendars is updated.
        </p>
        <label className="block space-y-1.5">
          <span className="text-[13px] font-medium text-[var(--ink-2)]">Calendar file</span>
          <input type="file" accept=".ics,.ical,.ifb,.icalendar,text/calendar" disabled={busy} onChange={(event) => void choose(event.target.files?.[0] ?? null)} className="block w-full text-[13.5px] text-[var(--ink)] file:mr-3 file:h-8 file:rounded-full file:border file:border-[var(--line-2)] file:bg-[var(--paper)] file:px-3 file:text-[13px] file:font-semibold file:text-[var(--ink)]" />
        </label>
        {reading ? <p role="status" className="text-[13.5px] text-[var(--ink-2)]">Reading the file…</p> : null}
        {empty ? <p className="text-[13.5px] text-[var(--ink)]">This file has no events to add.</p> : null}
        {preview && !empty ? (
          <div className="space-y-2">
            <p className="text-[13.5px] font-semibold text-[var(--ink)]">
              {preview.name || file?.name || 'Calendar file'} · {preview.events.length === 1 ? '1 event' : `${preview.events.length} events`} not yet over
            </p>
            {preview.leftOut > 0 ? <p className="text-[12.5px] text-[var(--ink-2)]">The first 300 are listed; {preview.leftOut} later ones are not.</p> : null}
            {preview.past.length > 0 ? (
              <label className="flex items-center gap-2 text-[13px] text-[var(--ink)]">
                <input type="checkbox" checked={showPast} onChange={(event) => setShowPast(event.target.checked)} className="h-4 w-4 accent-[var(--coral-strong)]" />
                Show past events too ({preview.past.length})
              </label>
            ) : null}
            {showPast && preview.pastLeftOut > 0 ? <p className="text-[12.5px] text-[var(--ink-2)]">The 300 most recent past events are listed; {preview.pastLeftOut} older ones are not.</p> : null}
            {calendars.length === 0 ? (
              <p className="text-[13.5px] text-[var(--ink-2)]">{collections === null ? 'Finding your calendars…' : 'You have no calendar to add these to.'}</p>
            ) : (
              <div className="rounded-[14px] border border-[var(--line)]">
                <IcsPickList key={round} picks={picks} calendars={calendars} busy={busy} onAdd={(uids, calendar) => void add(uids, calendar)} familyDefault={false} />
              </div>
            )}
          </div>
        ) : null}
        {message ? <p role="alert" className="text-[13.5px]">{message}</p> : null}
        <div className="flex justify-end">
          <button type="button" className={QUIET_BUTTON} onClick={onClose}>
            Cancel
          </button>
        </div>
      </div>
    </AdaptiveDialog>
  );
}
