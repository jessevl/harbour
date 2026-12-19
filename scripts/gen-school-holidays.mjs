#!/usr/bin/env node
/**
 * @file gen-school-holidays.mjs
 * @description Writes backend/internal/holidays/school-nl.json, the Dutch school holidays per region that Harbour ships
 * (the built-in term calendars), from the Dutch government's open data.
 *
 * Source: https://opendata.rijksoverheid.nl/v1/infotypes/schoolholidays?output=json (Rijksoverheid, published by the
 * Ministerie van Onderwijs, Cultuur en Wetenschap; licence CC0 1.0 Universal). The answer lists every school year the
 * ministry has published, usually two years ahead plus the advised later years.
 *
 * Usage: node scripts/gen-school-holidays.mjs [--from <file>] [--fetched YYYY-MM-DD] [--root <dir>]
 *   --from     read a saved answer instead of fetching it (the file is data only; it is parsed as JSON, never run).
 *   --fetched  the date the answer was fetched (default: today), written to the file's header.
 *   --root     repository root to write to (default: the repo containing this script).
 *
 * Harbour never fetches this at runtime: run the script when the ministry publishes a new year, look at the diff, and
 * commit it. Dates are converted to Europe/Amsterdam days; `to` is the last day off (inclusive). "heel Nederland" is
 * written to every region. Plain Node with no dependencies.
 */
import { readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

export const SOURCE = 'https://opendata.rijksoverheid.nl/v1/infotypes/schoolholidays?output=json';
const REGIONS = ['noord', 'midden', 'zuid'];
const day = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Amsterdam', year: 'numeric', month: '2-digit', day: '2-digit' });

/** The Amsterdam day of an ISO instant, YYYY-MM-DD. */
function amsterdamDay(iso) {
  const t = new Date(String(iso));
  if (Number.isNaN(t.getTime())) throw new Error(`not a date: ${JSON.stringify(iso)}`);
  return day.format(t);
}

const clean = (s) => String(s ?? '').replace(/\s+/g, ' ').trim();

/**
 * Turns the API's answer into the shipped file: per region the holidays in date order, each with its school year, its
 * name as published, the first and last day off, and whether the dates are binding (`compulsory`) or only advised.
 */
export function transform(raw, fetched) {
  if (!Array.isArray(raw)) throw new Error('the answer is not a list');
  const regions = Object.fromEntries(REGIONS.map((r) => [r, []]));
  const years = new Set();
  for (const doc of raw) {
    for (const c of Array.isArray(doc?.content) ? doc.content : []) {
      const year = clean(c.schoolyear);
      if (!/^\d{4}-\d{4}$/.test(year)) throw new Error(`bad school year ${JSON.stringify(c.schoolyear)}`);
      if (years.has(year)) continue; // the API repeats a year under another document now and then
      years.add(year);
      for (const v of Array.isArray(c.vacations) ? c.vacations : []) {
        const name = clean(v.type);
        if (!name || name.length > 60) throw new Error(`bad holiday name ${JSON.stringify(v.type)}`);
        for (const r of Array.isArray(v.regions) ? v.regions : []) {
          const region = clean(r.region).toLowerCase();
          const targets = region === 'heel nederland' ? REGIONS : REGIONS.includes(region) ? [region] : null;
          if (!targets) throw new Error(`unknown region ${JSON.stringify(r.region)}`);
          const from = amsterdamDay(r.startdate);
          const to = amsterdamDay(r.enddate);
          if (to < from) throw new Error(`${year} ${name} ${region} ends before it starts`);
          for (const t of targets) regions[t].push({ schoolYear: year, name, from, to, compulsory: clean(v.compulsorydates) === 'true' });
        }
      }
    }
  }
  if (years.size === 0) throw new Error('the answer has no school years');
  for (const r of REGIONS) regions[r].sort((a, b) => a.from.localeCompare(b.from));
  return {
    source: SOURCE,
    fetched,
    licence: 'CC0 1.0 Universal',
    publisher: 'Ministerie van Onderwijs, Cultuur en Wetenschap (rijksoverheid.nl)',
    notice: 'The autumn and spring holidays and the extra week of the May holiday are advised dates (compulsory: false); schools may set their own.',
    schoolYears: [...years].sort(),
    regions,
  };
}

async function main() {
  const argv = process.argv.slice(2);
  const arg = (name) => {
    const i = argv.indexOf(name);
    return i >= 0 ? argv[i + 1] : undefined;
  };
  const here = path.dirname(fileURLToPath(import.meta.url));
  const root = path.resolve(arg('--root') ?? path.join(here, '..'));
  const fetched = arg('--fetched') ?? new Date().toISOString().slice(0, 10);
  let raw;
  if (arg('--from')) {
    raw = JSON.parse(readFileSync(arg('--from'), 'utf8'));
  } else {
    const res = await fetch(SOURCE, { headers: { accept: 'application/json' } });
    if (!res.ok) throw new Error(`${SOURCE}: ${res.status}`);
    raw = await res.json();
  }
  const out = path.join(root, 'backend/internal/holidays/school-nl.json');
  writeFileSync(out, JSON.stringify(transform(raw, fetched), null, 2) + '\n');
  console.log(`wrote ${path.relative(root, out)}`);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main().catch((err) => {
    console.error(`gen-school-holidays: ${err.message}`);
    process.exit(1);
  });
}
