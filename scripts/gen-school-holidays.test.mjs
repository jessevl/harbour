/**
 * @file gen-school-holidays.test.mjs
 * @description Script tests for the school holidays generator: the API's shape becomes per-region holidays with Amsterdam days (an end at 21:59 or 22:59 UTC is the Sunday before midnight), "heel Nederland" goes to every region, a repeated school year is kept once, and unknown regions or bad dates are refused. The shipped file is what the transform makes of itself. Nothing is fetched.
 * Run with `node --test "scripts/*.test.mjs"` (part of `make check`).
 */
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { SOURCE, transform } from './gen-school-holidays.mjs';

const repo = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const year = (schoolyear, vacations) => ({ content: [{ title: 'Overzicht', schoolyear: `\n  ${schoolyear} \n`, vacations }] });
const vacation = (type, compulsory, regions) => ({ type: `\n   ${type} \n`, compulsorydates: String(compulsory), regions });

test('turns the API answer into per-region holidays', () => {
  const raw = [
    year('2026-2027', [
      vacation('Herfstvakantie', false, [
        { region: 'noord', startdate: '2026-10-10T00:00:00.000Z', enddate: '2026-10-18T21:59:00.000Z' },
        { region: 'midden', startdate: '2026-10-17T00:00:00.000Z', enddate: '2026-10-25T22:59:00.000Z' },
        { region: 'zuid', startdate: '2026-10-17T00:00:00.000Z', enddate: '2026-10-25T22:59:00.000Z' },
      ]),
      vacation('Kerstvakantie', true, [{ region: 'heel Nederland', startdate: '2026-12-19T00:00:00.000Z', enddate: '2027-01-03T22:59:00.000Z' }]),
    ]),
    year('2026-2027', [vacation('Kerstvakantie', true, [{ region: 'heel Nederland', startdate: '2026-12-01T00:00:00.000Z', enddate: '2026-12-02T22:59:00.000Z' }])]),
  ];
  const out = transform(raw, '2026-11-13');
  assert.equal(out.source, SOURCE);
  assert.equal(out.fetched, '2026-11-13');
  assert.deepEqual(out.schoolYears, ['2026-2027']);
  assert.deepEqual(out.regions.noord, [
    { schoolYear: '2026-2027', name: 'Herfstvakantie', from: '2026-10-10', to: '2026-10-18', compulsory: false },
    { schoolYear: '2026-2027', name: 'Kerstvakantie', from: '2026-12-19', to: '2027-01-03', compulsory: true },
  ]);
  assert.equal(out.regions.midden[0].to, '2026-10-25');
  assert.equal(out.regions.zuid.length, 2);
});

test('refuses what it does not know', () => {
  assert.throws(() => transform({}, 'x'), /not a list/);
  assert.throws(() => transform([], 'x'), /no school years/);
  assert.throws(() => transform([year('2026-2027', [vacation('X', true, [{ region: 'west', startdate: '2026-10-10T00:00:00Z', enddate: '2026-10-11T00:00:00Z' }])])], 'x'), /unknown region/);
  assert.throws(() => transform([year('2026-2027', [vacation('X', true, [{ region: 'noord', startdate: 'soon', enddate: '2026-10-11T00:00:00Z' }])])], 'x'), /not a date/);
  assert.throws(() => transform([year('2026-2027', [vacation('X', true, [{ region: 'noord', startdate: '2026-10-12T00:00:00Z', enddate: '2026-10-11T00:00:00Z' }])])], 'x'), /ends before/);
  assert.throws(() => transform([year('next', [])], 'x'), /bad school year/);
});

test('the shipped file has every region and its header', () => {
  const shipped = JSON.parse(readFileSync(path.join(repo, 'backend/internal/holidays/school-nl.json'), 'utf8'));
  assert.equal(shipped.source, SOURCE);
  assert.match(shipped.fetched, /^\d{4}-\d{2}-\d{2}$/);
  for (const region of ['noord', 'midden', 'zuid']) assert.ok(shipped.regions[region].length >= 10, region);
});
