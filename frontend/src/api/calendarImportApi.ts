/**
 * @file calendarImportApi.ts
 * @description The typed client of docs/api/calendars.md, "Importing a calendar file": the preview of an uploaded `.ics` (its name, the events not yet over and the past ones, how many the 300 cap left out), the import of the picked events into a calendar, and its Undo. The events have the shape of the mail's calendar-file finding, so the same pick list shows them.
 * Used by: ui/ImportCalendarDialog.
 */
import { pb } from './client';
import { parseIcs } from './mailParse';
import type { FoundIcsEvent } from './mailTypes';
import { isRecord } from './parse';

export interface ImportPreview {
  name: string;
  events: FoundIcsEvent[];
  past: FoundIcsEvent[];
  /** Events not yet over that the 300 cap left out. */
  leftOut: number;
  /** Past events the cap left out (the oldest). */
  pastLeftOut: number;
}

export interface ImportedObject {
  id: string;
  etag: string;
  collection: string;
  created: boolean;
}

export interface ImportResult {
  objects: ImportedObject[];
  added: number;
  updated: number;
}

const count = (value: unknown): number => (typeof value === 'number' && Number.isFinite(value) ? value : 0);

/** Reads a preview answer; anything that is not one is an empty file. */
export function parsePreview(data: unknown): ImportPreview {
  const d = isRecord(data) ? data : {};
  const name = typeof d.name === 'string' ? d.name : '';
  return {
    name,
    events: parseIcs({ name, events: d.events })?.events ?? [],
    past: parseIcs({ name, events: d.past })?.events ?? [],
    leftOut: count(d.leftOut),
    pastLeftOut: count(d.pastLeftOut),
  };
}

function parseResult(data: unknown): ImportResult {
  const d = isRecord(data) ? data : {};
  const objects = (Array.isArray(d.objects) ? d.objects : []).filter(isRecord).map((o) => ({
    id: typeof o.id === 'string' ? o.id : '',
    etag: typeof o.etag === 'string' ? o.etag : '',
    collection: typeof o.collection === 'string' ? o.collection : '',
    created: o.created === true,
  }));
  return { objects, added: count(d.added), updated: count(d.updated) };
}

export async function previewCalendarFile(file: File): Promise<ImportPreview> {
  const form = new FormData();
  form.append('file', file);
  return parsePreview(await pb.send('/api/calendar/import/preview', { method: 'POST', body: form }));
}

export async function importCalendarFile(file: File, calendar: string, uids: readonly string[]): Promise<ImportResult> {
  const form = new FormData();
  form.append('file', file);
  form.append('calendar', calendar);
  form.append('picks', JSON.stringify(uids));
  return parseResult(await pb.send('/api/calendar/import', { method: 'POST', body: form }));
}

/** Takes back the events an import made; refused (409) when one changed since. */
export async function undoCalendarImport(objects: readonly ImportedObject[]): Promise<void> {
  const made = objects.filter((o) => o.created).map((o) => ({ id: o.id, etag: o.etag }));
  if (made.length === 0) return;
  await pb.send('/api/calendar/import/undo', { method: 'POST', body: { objects: made } });
}
