/**
 * @file settingsServer.ts
 * @description In-memory stand-ins for two contracts the settings pages use: device passwords (docs/api/devices.md: the list, a new device with its secret once and the QR text by platform, an Apple device's companion row, rename, revoke, the household's list) and who sees a calendar (docs/api/calendars.md, Visibility: the viewer rows with their caps and the later ones greyed, rules, leave out, and the day preview with each level's redaction). Only reached through the fixtures switch (mode.ts), as its own chunk; the real server replaces it in wave 2.
 * Used by: devicesApi and visibilityApi, behind `fixtureMode()`.
 */
import type { Level } from '../davTypes';
import type { CollectionVisibility, CreatedDevice, Device, DeviceInput, HouseholdDevice, PreviewInstance, Viewer, VisibilityChange, VisibilityPreview } from '../devicesTypes';

const SERVER = 'https://home.example.org/dav/';
const USER = 'jelle@harbour.test';

let devices: Device[] = [];
let nextDevice = 1;

function seed(): void {
  if (devices.length > 0 || nextDevice > 1) return;
  nextDevice = 3;
  devices = [
    { id: 'd3v1c3000000002', name: 'MacBook Air', platform: 'macos', books: 'family', created: '2026-10-20 08:00:00.000Z', lastSeenAt: '2026-11-08 07:30:00.000Z', lastClient: 'macos', revokedAt: '', companion: '' },
    { id: 'd3v1c3000000003', name: 'MacBook Air · Only mine', platform: 'macos', books: 'mine', created: '2026-10-20 08:00:00.000Z', lastSeenAt: '', lastClient: '', revokedAt: '', companion: 'd3v1c3000000002' },
    { id: 'd3v1c3000000001', name: 'Fold phone', platform: 'android', books: 'all', created: '2026-10-02 08:00:00.000Z', lastSeenAt: '2026-11-08 18:10:00.000Z', lastClient: 'davx5', revokedAt: '', companion: '' },
  ];
}

export function listDevices(): Device[] {
  seed();
  return [...devices].sort((a, b) => b.created.localeCompare(a.created));
}

const BASE32 = 'abcdefghijklmnopqrstuvwxyz234567';
const secret = () => Array.from({ length: 32 }, () => BASE32[Math.floor(Math.random() * 32)]).join('');

export function createDevice(input: DeviceInput): CreatedDevice {
  seed();
  const name = input.name.trim();
  if (name === '' || name.length > 100) throw Object.assign(new Error('Give the device a name of up to 100 characters'), { status: 400 });
  const id = `d3v1c3x${String(nextDevice++).padStart(8, '0')}`;
  const apple = input.platform === 'ios' || input.platform === 'macos';
  const wanted = input.books ?? 'all';
  const device: Device = { id, name, platform: input.platform, books: apple && wanted === 'all' ? 'family' : wanted, created: new Date().toISOString(), lastSeenAt: '', lastClient: '', revokedAt: '', companion: '' };
  devices.push(device);
  if (apple && wanted === 'all') devices.push({ ...device, id: `${id}c`, name: `${name} · Only mine`, books: 'mine', companion: id });
  const password = `${id}.${secret()}`;
  const host = 'home.example.org';
  const qr =
    input.platform === 'android'
      ? { kind: 'davx5' as const, text: `davx5://${encodeURIComponent(USER)}:${encodeURIComponent(password)}@${host}/dav/` }
      : apple
        ? { kind: 'apple-profile' as const, text: `https://${host}/api/devices/setup/${secret()}` }
        : { kind: 'url' as const, text: SERVER };
  return { device, username: USER, password, server: SERVER, qr, profileUrl: apple ? qr.text : '' };
}

export function renameDevice(id: string, name: string): Device {
  seed();
  const found = devices.find((d) => d.id === id);
  if (!found) throw Object.assign(new Error('Not found'), { status: 404 });
  devices = devices.map((d) => (d.id === id ? { ...d, name } : d.companion === id ? { ...d, name: `${name} · Only mine` } : d));
  return { ...found, name };
}

export function revokeDevice(id: string): void {
  seed();
  if (!devices.some((d) => d.id === id)) throw Object.assign(new Error('Not found'), { status: 404 });
  const at = new Date().toISOString();
  devices = devices.map((d) => (d.id === id || d.companion === id ? { ...d, revokedAt: at } : d));
}

export function householdDevices(): HouseholdDevice[] {
  return listDevices().filter((d) => d.revokedAt === '').map((d) => ({ user: 'me', id: d.id, name: d.name, platform: d.platform, lastSeenAt: d.lastSeenAt, lastClient: d.lastClient }));
}

// ---- Visibility ----------------------------------------------------------------------------

const ORDER: Level[] = ['hidden', 'busy', 'busy-place', 'titles', 'everything'];
const rank = (l: Level) => ORDER.indexOf(l);

interface Rules {
  leaveOut: boolean;
  levels: Record<string, Level | undefined>;
}

const rules = new Map<string, Rules>();
const KIDS = 'role:kid';
const MILA = 'user:mila';

const DEFAULTS: Record<string, Level> = { [MILA]: 'titles', [KIDS]: 'busy' };

function rulesOf(collection: string): Rules {
  const found = rules.get(collection);
  if (found) return found;
  const made: Rules = { leaveOut: collection === 'c0l1w0rk00000001', levels: {} };
  rules.set(collection, made);
  return made;
}

function viewers(collection: string): Viewer[] {
  const r = rulesOf(collection);
  const work = collection === 'c0l1w0rk00000001';
  const row = (viewer: string, label: string, members: string[], cap: Level): Viewer => {
    const own = r.levels[viewer];
    const fallback = work ? 'busy' : (DEFAULTS[viewer] ?? 'busy');
    return { viewer, label, members, level: rank(own ?? fallback) > rank(cap) ? cap : (own ?? fallback), from: own ? 'rule' : 'default', cap, available: true };
  };
  const later = (viewer: string, label: string): Viewer => ({ viewer, label, members: [], level: 'hidden', from: 'default', cap: 'busy', available: false });
  return [row(MILA, 'Mila', ['mila'], 'everything'), row(KIDS, 'Kids', ['nina', 'tim', 'pip'], 'busy'), later('family-page', 'The web')];
}

export function getVisibility(collection: string): CollectionVisibility {
  return { collection, leaveOut: rulesOf(collection).leaveOut, viewers: viewers(collection) };
}

export function putVisibility(collection: string, change: VisibilityChange): CollectionVisibility {
  const r = rulesOf(collection);
  if (change.leaveOut !== undefined) r.leaveOut = change.leaveOut;
  for (const rule of change.rules) r.levels[rule.viewer] = rule.level ?? undefined;
  return getVisibility(collection);
}

const DAY_EVENTS: Array<{ summary: string; from: string; to: string; place: string; where: string; transp?: 'transparent' }> = [
  { summary: 'Roadmap review', from: '10:00', to: '11:00', place: 'online', where: 'Teams' },
  { summary: '1:1 with the manager', from: '14:00', to: '14:45', place: 'office', where: 'Room 3.12' },
  { summary: 'Lunch walk', from: '12:30', to: '13:00', place: 'out', where: 'Park', transp: 'transparent' },
];

/** What a viewer's level keeps of an event (docs/api/calendars.md, What each level keeps). */
function redact(date: string, event: (typeof DAY_EVENTS)[number], level: Level, leaveOut: boolean, collection: string): PreviewInstance | null {
  if (level === 'hidden' || (leaveOut && event.transp === 'transparent')) return null;
  const base = { objectId: `${collection}/${event.from}`, start: `${date}T${event.from}:00+01:00`, end: `${date}T${event.to}:00+01:00`, allDay: false };
  if (level === 'busy') return { ...base, summary: 'Busy', level };
  if (level === 'busy-place') return { ...base, summary: 'Busy', location: event.place, level };
  return { ...base, summary: event.summary, location: event.where, level };
}

export function preview(collection: string, date: string, wanted: string[]): VisibilityPreview {
  const r = rulesOf(collection);
  const known = viewers(collection).filter((v) => v.available);
  // A viewer the rules do not list is the owner (the page asks for "You" as user:<me>): everything.
  const columns = wanted.map((key) => {
    const v = known.find((k) => k.viewer === key);
    return { viewer: key, label: v?.label ?? "You", instances: DAY_EVENTS.map((e) => redact(date, e, v?.level ?? "everything", v ? r.leaveOut : false, collection)).filter((x): x is PreviewInstance => x !== null) };
  });
  return { date, columns };
}

/** The signed-in person's own calendars, as the visibility page lists them. */
export function myCalendars(): Array<{ id: string; name: string; work: boolean }> {
  return [
    { id: 'c0l1j3ll30000001', name: 'Personal', work: false },
    { id: 'c0l1w0rk00000001', name: 'Work', work: true },
  ];
}
