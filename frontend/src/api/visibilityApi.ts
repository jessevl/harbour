/**
 * @file visibilityApi.ts
 * @description The typed client of the visibility endpoints of docs/api/calendars.md: who sees one of the caller's calendars at which level, changing it (a level per viewer, `null` for the default, and leave out), and the day preview ("Tuesday 10 November, as each sees it"). The caller's own calendars come from the calendar collections. With the fixtures switch on (api/fixtures/mode.ts) the same calls are answered by an in-memory rule set.
 * Used by: the Personal in Harbour settings page.
 */
import { getCollections } from './calendarApi';
import { pb } from './client';
import type { CollectionVisibility, VisibilityChange, VisibilityPreview } from './devicesTypes';
import { fixtureMode } from './fixtures/mode';

async function fixtures() {
  return import('./fixtures/settingsServer');
}

/** A calendar of the caller's that others can be allowed to see. */
export interface MyCalendar {
  id: string;
  name: string;
  work: boolean;
}

export async function getMyCalendars(me: string): Promise<MyCalendar[]> {
  if (fixtureMode()) return (await fixtures()).myCalendars();
  const all = await getCollections();
  return all.filter((c) => c.owner === me && c.computed === '' && c.component === 'VEVENT').map((c) => ({ id: c.id, name: c.name, work: c.work }));
}

export async function getVisibility(collection: string): Promise<CollectionVisibility> {
  if (fixtureMode()) return (await fixtures()).getVisibility(collection);
  return (await pb.send(`/api/visibility/collections/${encodeURIComponent(collection)}`, { method: 'GET' })) as CollectionVisibility;
}

export async function putVisibility(collection: string, change: VisibilityChange): Promise<CollectionVisibility> {
  if (fixtureMode()) return (await fixtures()).putVisibility(collection, change);
  return (await pb.send(`/api/visibility/collections/${encodeURIComponent(collection)}`, { method: 'PUT', body: change })) as CollectionVisibility;
}

export async function getPreview(collection: string, date: string, viewers: string[]): Promise<VisibilityPreview> {
  if (fixtureMode()) return (await fixtures()).preview(collection, date, viewers);
  return (await pb.send('/api/visibility/preview', { method: 'GET', query: { collection, date, viewers: viewers.join(',') } })) as VisibilityPreview;
}
