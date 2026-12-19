/**
 * @file zones.ts
 * @description Searching time zones by what people call them: a city ("New York", "Tokyo"), a country or a common name ("India", "Holland", "Pacific"), or the zone id ("America/New_York"). The zones are the browser's own list (`Intl.supportedValuesOf('timeZone')`) with a small table of names for the ones whose id is not what anyone says; each result reads "New York · UTC−5" (the offset now, "UTC+5:30" for half hours). No dependency, nothing fetched.
 * Used by: ZoneField (the second-zone picker and the event panels' time-zone row).
 */

/** Names people use, for the zone they mean. Lower case; a name matches when it starts with what was typed or contains it as a word. */
const ALIASES: ReadonlyArray<readonly [string, string]> = [
  ['new york', 'America/New_York'], ['nyc', 'America/New_York'], ['eastern', 'America/New_York'], ['us east', 'America/New_York'], ['usa', 'America/New_York'], ['united states', 'America/New_York'], ['america', 'America/New_York'],
  ['los angeles', 'America/Los_Angeles'], ['california', 'America/Los_Angeles'], ['pacific', 'America/Los_Angeles'], ['us west', 'America/Los_Angeles'], ['san francisco', 'America/Los_Angeles'], ['seattle', 'America/Los_Angeles'],
  ['central', 'America/Chicago'], ['texas', 'America/Chicago'], ['mountain', 'America/Denver'], ['hawaii', 'Pacific/Honolulu'], ['alaska', 'America/Anchorage'],
  ['canada', 'America/Toronto'], ['mexico', 'America/Mexico_City'], ['brazil', 'America/Sao_Paulo'], ['argentina', 'America/Argentina/Buenos_Aires'], ['chile', 'America/Santiago'], ['colombia', 'America/Bogota'], ['peru', 'America/Lima'],
  ['uk', 'Europe/London'], ['united kingdom', 'Europe/London'], ['britain', 'Europe/London'], ['england', 'Europe/London'], ['scotland', 'Europe/London'], ['ireland', 'Europe/Dublin'], ['portugal', 'Europe/Lisbon'],
  ['netherlands', 'Europe/Amsterdam'], ['holland', 'Europe/Amsterdam'], ['nederland', 'Europe/Amsterdam'], ['germany', 'Europe/Berlin'], ['duitsland', 'Europe/Berlin'], ['france', 'Europe/Paris'], ['frankrijk', 'Europe/Paris'],
  ['spain', 'Europe/Madrid'], ['italy', 'Europe/Rome'], ['belgium', 'Europe/Brussels'], ['switzerland', 'Europe/Zurich'], ['austria', 'Europe/Vienna'], ['poland', 'Europe/Warsaw'], ['sweden', 'Europe/Stockholm'], ['norway', 'Europe/Oslo'], ['denmark', 'Europe/Copenhagen'], ['finland', 'Europe/Helsinki'], ['greece', 'Europe/Athens'], ['turkey', 'Europe/Istanbul'], ['russia', 'Europe/Moscow'],
  ['india', 'Asia/Kolkata'], ['delhi', 'Asia/Kolkata'], ['mumbai', 'Asia/Kolkata'], ['bangalore', 'Asia/Kolkata'], ['pakistan', 'Asia/Karachi'], ['bangladesh', 'Asia/Dhaka'], ['china', 'Asia/Shanghai'], ['beijing', 'Asia/Shanghai'], ['japan', 'Asia/Tokyo'], ['korea', 'Asia/Seoul'],
  ['thailand', 'Asia/Bangkok'], ['vietnam', 'Asia/Ho_Chi_Minh'], ['indonesia', 'Asia/Jakarta'], ['philippines', 'Asia/Manila'], ['uae', 'Asia/Dubai'], ['emirates', 'Asia/Dubai'], ['saudi arabia', 'Asia/Riyadh'], ['israel', 'Asia/Jerusalem'], ['iran', 'Asia/Tehran'],
  ['australia', 'Australia/Sydney'], ['new zealand', 'Pacific/Auckland'], ['south africa', 'Africa/Johannesburg'], ['egypt', 'Africa/Cairo'], ['kenya', 'Africa/Nairobi'], ['nigeria', 'Africa/Lagos'],
];

/** Browsers list some zones under their older name. */
const OLD_NAMES: Readonly<Record<string, string>> = { 'Asia/Kolkata': 'Asia/Calcutta', 'Asia/Ho_Chi_Minh': 'Asia/Saigon', 'Asia/Kathmandu': 'Asia/Katmandu', 'America/Argentina/Buenos_Aires': 'America/Buenos_Aires' };

export interface ZoneOption {
  id: string;
  /** "New York" */
  city: string;
  /** "New York · UTC−5" */
  label: string;
}

const MINUS = '−';

/** "UTC−5" or "UTC+5:30" for a zone now. */
export function offsetLabel(zone: string, at: Date = new Date()): string {
  let text: string;
  try {
    text = new Intl.DateTimeFormat('en-GB', { timeZone: zone, timeZoneName: 'longOffset' }).formatToParts(at).find((part) => part.type === 'timeZoneName')?.value ?? '';
  } catch {
    return 'UTC';
  }
  const match = /([+-])(\d{2}):(\d{2})/.exec(text);
  if (!match) return 'UTC';
  const hours = Number(match[2]);
  const minutes = match[3] === '00' ? '' : `:${match[3]}`;
  return `UTC${match[1] === '-' ? MINUS : '+'}${hours}${minutes}`;
}

/** "America/Argentina/Buenos_Aires" as "Buenos Aires". */
export function cityOf(zone: string): string {
  return (zone.split('/').pop() ?? zone).replace(/_/g, ' ');
}

/** The zones this browser knows, UTC included (some browsers leave it out of the list). */
export function zoneIds(): string[] {
  const names = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : [];
  return names.includes('UTC') ? names : [...names, 'UTC'];
}

export function zoneOption(id: string, at?: Date): ZoneOption {
  const city = cityOf(id);
  return { id, city, label: `${city} · ${offsetLabel(id, at)}` };
}

const fold = (text: string) => text.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase().trim();

/** Zones matching what was typed, best first: a name or city that starts with it, then one with it as a word, then any with it inside; at most `limit`. */
export function searchZones(query: string, ids: readonly string[] = zoneIds(), limit = 8): ZoneOption[] {
  const q = fold(query).replace(/_/g, ' ');
  if (q === '') return [];
  const known = new Set(ids);
  const scored = new Map<string, number>();
  const bump = (name: string, score: number) => {
    const id = known.has(name) ? name : (OLD_NAMES[name] ?? '');
    if (known.has(id) && (scored.get(id) ?? 99) > score) scored.set(id, score);
  };
  for (const [name, id] of ALIASES) {
    if (name === q) bump(id, 0);
    else if (name.startsWith(q)) bump(id, 1);
    else if (q.length >= 3 && name.includes(q)) bump(id, 3);
  }
  for (const id of ids) {
    const city = fold(cityOf(id));
    const whole = fold(id).replace(/_/g, ' ');
    if (city === q || whole === q) bump(id, 0);
    else if (city.startsWith(q)) bump(id, 1);
    else if (city.split(' ').some((word) => word.startsWith(q))) bump(id, 2);
    else if (q.length >= 3 && whole.includes(q)) bump(id, 3);
  }
  return [...scored.entries()]
    .sort((a, b) => a[1] - b[1] || cityOf(a[0]).localeCompare(cityOf(b[0])))
    .slice(0, limit)
    .map(([id]) => zoneOption(id));
}
