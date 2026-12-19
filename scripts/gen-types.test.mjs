/**
 * @file gen-types.test.mjs
 * @description Script tests for the property generator and check-generated.sh: writing, idempotence, --check on fresh
 * and stale output, a missing source, and name clashes. Everything runs against a temporary root.
 * Run with `node --test "scripts/*.test.mjs"` (part of `make check`).
 */
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { after, test } from 'node:test';
import { fileURLToPath } from 'node:url';

const repo = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const gen = path.join(repo, 'scripts/gen-types.mjs');
const check = path.join(repo, 'scripts/check-generated.sh');
const goOut = 'backend/internal/props/generated.go';
const tsOut = 'frontend/src/generated/props.ts';

const tmpDirs = [];
after(() => tmpDirs.forEach((d) => rmSync(d, { recursive: true, force: true })));

const prop = (name, key, extra = {}) => ({
  name,
  key,
  components: ['VEVENT'],
  valueType: 'TEXT',
  list: false,
  repeats: false,
  ref: 'none',
  level: 'titles',
 
  meaning: 'Test property',
  ...extra,
});

// Params and enums on purpose: X-STATE appears on two properties, as in the real registry.
const source = {
  properties: [
    prop('X-HARBOUR-ESCORT', 'escort', {
      params: [
        { name: 'X-STATE', key: 'state', valueType: 'TEXT', enum: ['YES', 'ASKED'], default: 'YES', required: false, meaning: 'Who said yes, "quoted"' },
        { name: 'X-ASKED-BY', key: 'askedBy', valueType: 'TEXT', ref: 'person', required: false, meaning: 'Who asked' },
      ],
    }),
    prop('X-HARBOUR-SCHOOL-GROUP', 'schoolGroup', { components: ['VCARD'], meaning: "The kid's group", enum: ['A-B', 'C'] }),
    prop('X-HARBOUR-ESCORT-BACK', 'escortBack', {
      params: [{ name: 'X-STATE', key: 'state', valueType: 'TEXT', enum: ['YES', 'ASKED'], required: false, meaning: 'As on the escort' }],
    }),
  ],
  parameters: [{ name: 'X-HARBOUR-AUTO', key: 'auto', on: ['VEVENT.EXDATE'], valueType: 'TEXT', enum: ['TERM'], meaning: 'Auto' }],
};

function scratchRoot(withSource = true) {
  const dir = mkdtempSync(path.join(tmpdir(), 'harbour-gen-'));
  tmpDirs.push(dir);
  if (withSource) {
    mkdirSync(path.join(dir, 'shared'), { recursive: true });
    writeFileSync(path.join(dir, 'shared/harbour-properties.json'), JSON.stringify(source, null, 2));
  }
  return dir;
}

const read = (root, file) => readFileSync(path.join(root, file), 'utf8');
const runGen = (root, ...args) => spawnSync('node', [gen, '--root', root, ...args], { encoding: 'utf8' });
const runCheck = (root) => spawnSync('bash', [check], { env: { ...process.env, HARBOUR_ROOT: root }, encoding: 'utf8' });

test('write mode creates both files with the generated header and the constants', () => {
  const root = scratchRoot();
  const res = runGen(root);
  assert.equal(res.status, 0, res.stderr);
  const go = read(root, goOut);
  const ts = read(root, tsOut);
  assert.match(go, /DO NOT EDIT/);
  assert.match(ts, /DO NOT EDIT/);
  assert.match(go, /const PropEscort = "X-HARBOUR-ESCORT"/);
  assert.match(go, /const PropSchoolGroup = "X-HARBOUR-SCHOOL-GROUP"/);
  assert.match(ts, /Escort: "X-HARBOUR-ESCORT"/);
  assert.match(ts, /SchoolGroup: "X-HARBOUR-SCHOOL-GROUP"/);
  assert.equal(go.match(/^const Prop/gm)?.length, 3);
});

test('the whole registry is emitted: params, enum values, standard parameters and the helpers', () => {
  const root = scratchRoot();
  assert.equal(runGen(root).status, 0);
  const go = read(root, goOut);
  const ts = read(root, tsOut);
  // One constant per parameter and per enum value; X-STATE is declared on two properties and emitted once.
  assert.match(go, /const ParamState = "X-STATE"/);
  assert.match(go, /const ParamAskedBy = "X-ASKED-BY"/);
  assert.match(go, /const ParamAuto = "X-HARBOUR-AUTO"/);
  assert.match(go, /const StateAsked = "ASKED"/);
  assert.match(go, /const SchoolGroupAB = "A-B"/);
  assert.equal(go.match(/^const ParamState /gm)?.length, 1);
  assert.match(go, /func IsHarbour\(name string\) bool/);
  assert.match(go, /Params: \[\]Param\{\{Name: "X-STATE"/);
  assert.match(go, /var Parameters = \[\]StandardParam\{\n\t\{Name: "X-HARBOUR-AUTO"/);
  assert.match(ts, /PROP_BY_KEY = \{\n  escort: "X-HARBOUR-ESCORT",\n  schoolGroup:/);
  assert.match(ts, /export type StateValue = "YES" \| "ASKED";/);
  assert.match(ts, /export const PARAMETERS: readonly StandardParamDef\[\] = \[\n  \{ name: "X-HARBOUR-AUTO"/);
  assert.match(ts, /list: false, repeats: false, ref: "none"/);
});

test('the Go output is in gofmt form when gofmt is available', (t) => {
  const root = scratchRoot();
  runGen(root);
  const res = spawnSync('gofmt', ['-l', path.join(root, goOut)], { encoding: 'utf8' });
  if (res.error) return t.skip('gofmt not installed');
  assert.equal(res.stdout.trim(), '', 'gofmt would change the generated file');
});

test('a source that does not match the schema fails with the JSON pointer of the first error', () => {
  const root = scratchRoot();
  const bad = structuredClone(source);
  bad.properties[1].level = 'secret';
  writeFileSync(path.join(root, 'shared/harbour-properties.json'), JSON.stringify(bad));
  let res = runGen(root);
  assert.equal(res.status, 1);
  assert.match(res.stderr, /\/properties\/1\/level/);
  assert.equal(existsSync(path.join(root, goOut)), false, 'nothing is written');

  const missing = structuredClone(source);
  delete missing.properties[0].meaning;
  writeFileSync(path.join(root, 'shared/harbour-properties.json'), JSON.stringify(missing));
  res = runGen(root);
  assert.equal(res.status, 1);
  assert.match(res.stderr, /\/properties\/0: missing required property meaning/);

  const extra = structuredClone(source);
  extra.properties[0].colour = 'red';
  writeFileSync(path.join(root, 'shared/harbour-properties.json'), JSON.stringify(extra));
  assert.match(runGen(root).stderr, /\/properties\/0\/colour: property is not allowed/);
});

test('write mode is idempotent', () => {
  const root = scratchRoot();
  runGen(root);
  const first = [read(root, goOut), read(root, tsOut)];
  runGen(root);
  assert.deepEqual([read(root, goOut), read(root, tsOut)], first);
});

test('--check passes right after writing', () => {
  const root = scratchRoot();
  runGen(root);
  const res = runGen(root, '--check');
  assert.equal(res.status, 0, res.stderr);
  assert.equal(runCheck(root).status, 0);
});

test('--check fails when a generated file was edited, and when the source changed', () => {
  const root = scratchRoot();
  runGen(root);
  writeFileSync(path.join(root, goOut), `${read(root, goOut)}// hand edit\n`);
  let res = runGen(root, '--check');
  assert.equal(res.status, 1);
  assert.match(res.stderr, /generated\.go/);
  assert.equal(runCheck(root).status, 1);

  runGen(root);
  writeFileSync(path.join(root, 'shared/harbour-properties.json'), JSON.stringify({ properties: [prop('X-HARBOUR-ONLY', 'only')], parameters: [] }));
  res = runGen(root, '--check');
  assert.equal(res.status, 1);
  assert.match(res.stderr, /props\.ts/);
});

test('--check fails when the generated files do not exist yet, and writes nothing', () => {
  const root = scratchRoot();
  const res = runGen(root, '--check');
  assert.equal(res.status, 1);
  assert.equal(existsSync(path.join(root, goOut)), false);
});

test('a missing source file produces empty constant sets', () => {
  const root = scratchRoot(false);
  assert.equal(runGen(root).status, 0);
  assert.match(read(root, goOut), /var All = \[\]Property\{\}/);
  assert.match(read(root, tsOut), /export const PROPS = \{\} as const;/);
  assert.equal(runGen(root, '--check').status, 0);
});

test('two names that produce the same constant fail', () => {
  const root = scratchRoot();
  writeFileSync(path.join(root, 'shared/harbour-properties.json'), JSON.stringify({ properties: [prop('X-HARBOUR-A-B', 'sameKey'), prop('X-HARBOUR-AB', 'sameKey')], parameters: [] }));
  const res = runGen(root);
  assert.equal(res.status, 1);
  assert.match(res.stderr, /same constant name|reuses the key/);
});

test('the committed generated files are up to date', () => {
  const res = runCheck(repo);
  assert.equal(res.status, 0, res.stderr);
});

// ---------------------------------------------------------------------------------------------------------------
// The kinds of care (shared/care-kinds.json)
// ---------------------------------------------------------------------------------------------------------------

const careGoOut = 'backend/internal/care/kinds/generated.go';
const careTsOut = 'frontend/src/generated/careKinds.ts';

const careKind = (id, extra = {}) => ({
  id,
  ical: id.toUpperCase(),
  family: 'learning',
  hue: 'yellow',
  icon: 'school',
  at: 'place',
  placeKind: true,
  careDay: true,
  label: `Label of ${id}`,
  short: `Short ${id}`,
  ...extra,
});

const careSource = {
  $schema: './care-kinds.schema.json',
  description: 'Test kinds',
  kinds: [careKind('school'), careKind('helper-ours', { ical: 'HELPER-OURS', family: 'helpers', hue: 'brown', at: 'helpers', placeKind: false, label: '{helpers} at ours’' }), careKind('home', { family: 'home', hue: 'gray', at: 'adult', placeKind: false, careDay: false })],
};

function careRoot(kinds = careSource) {
  const dir = scratchRoot();
  writeFileSync(path.join(dir, 'shared/care-kinds.json'), JSON.stringify(kinds));
  return dir;
}

test('care kinds: both files are written with constants, the registry and the words', () => {
  const root = careRoot();
  const res = runGen(root);
  assert.equal(res.status, 0, res.stderr);
  const go = read(root, careGoOut);
  const ts = read(root, careTsOut);
  assert.match(go, /DO NOT EDIT/);
  assert.match(ts, /DO NOT EDIT/);
  assert.match(go, /const KindSchool = "school"/);
  assert.match(go, /const KindHelperOurs = "helper-ours"/);
  assert.match(go, /\{ID: "home", Ical: "HOME", Family: "home", Hue: "gray", Icon: "school", At: "adult", PlaceKind: false, CareDay: false/);
  assert.match(go, /func Lookup\(id string\) \(Kind, bool\)/);
  assert.match(ts, /export type CareKindId = /);
  assert.match(ts, /"helper-ours": CARE_KINDS\[1\],/);
  assert.match(ts, /export const PLACE_KINDS: readonly CareKindId\[\] = \["school"\];/);
  assert.match(ts, /label: "\{helpers\} at ours’"/);
});

test('care kinds: the Go output is in gofmt form when gofmt is available', (t) => {
  const root = careRoot();
  runGen(root);
  const res = spawnSync('gofmt', ['-l', path.join(root, careGoOut)], { encoding: 'utf8' });
  if (res.error) return t.skip('gofmt not installed');
  assert.equal(res.stdout.trim(), '', 'gofmt would change the generated file');
});

test('care kinds: idempotent, and --check passes after writing and fails on a hand edit or a changed source', () => {
  const root = careRoot();
  runGen(root);
  const first = [read(root, careGoOut), read(root, careTsOut)];
  runGen(root);
  assert.deepEqual([read(root, careGoOut), read(root, careTsOut)], first);
  assert.equal(runGen(root, '--check').status, 0);

  writeFileSync(path.join(root, careTsOut), `${read(root, careTsOut)}// hand edit\n`);
  let res = runGen(root, '--check');
  assert.equal(res.status, 1);
  assert.match(res.stderr, /careKinds\.ts/);

  runGen(root);
  writeFileSync(path.join(root, 'shared/care-kinds.json'), JSON.stringify({ ...careSource, kinds: [careKind('school')] }));
  res = runGen(root, '--check');
  assert.equal(res.status, 1);
  assert.match(res.stderr, /generated\.go/);
});

test('care kinds: a source that does not match the schema fails with the JSON pointer and writes nothing', () => {
  const bad = structuredClone(careSource);
  bad.kinds[1].hue = 'coral';
  let root = careRoot(bad);
  let res = runGen(root);
  assert.equal(res.status, 1);
  assert.match(res.stderr, /\/kinds\/1\/hue/);
  assert.equal(existsSync(path.join(root, careGoOut)), false);

  const missing = structuredClone(careSource);
  delete missing.kinds[0].short;
  root = careRoot(missing);
  assert.match(runGen(root).stderr, /\/kinds\/0: missing required property short/);

  const extra = structuredClone(careSource);
  extra.kinds[2].colour = 'red';
  root = careRoot(extra);
  assert.match(runGen(root).stderr, /\/kinds\/2\/colour: property is not allowed/);
});

test('care kinds: duplicate ids, duplicate ical values and inconsistent flags fail', () => {
  let res = runGen(careRoot({ ...careSource, kinds: [careKind('school'), careKind('school')] }));
  assert.equal(res.status, 1);
  assert.match(res.stderr, /share the id school/);

  res = runGen(careRoot({ ...careSource, kinds: [careKind('school'), careKind('pre', { ical: 'SCHOOL' })] }));
  assert.match(res.stderr, /share the ical SCHOOL/);

  res = runGen(careRoot({ ...careSource, kinds: [careKind('home', { at: 'adult' })] }));
  assert.match(res.stderr, /is a place kind but happens at adult/);
});

test('without care-kinds.json no care files are written or required', () => {
  const root = scratchRoot();
  assert.equal(runGen(root).status, 0);
  assert.equal(existsSync(path.join(root, careGoOut)), false);
  assert.equal(existsSync(path.join(root, careTsOut)), false);
  assert.equal(runGen(root, '--check').status, 0);
});

test('the committed care kinds files hold every kind of shared/care-kinds.json', () => {
  const source = JSON.parse(readFileSync(path.join(repo, 'shared/care-kinds.json'), 'utf8'));
  const go = read(repo, careGoOut);
  const ts = read(repo, careTsOut);
  for (const k of source.kinds) {
    assert.ok(go.includes(`{ID: ${JSON.stringify(k.id)}, Ical: ${JSON.stringify(k.ical)}`), `Go lacks ${k.id}`);
    assert.ok(ts.includes(`{ id: ${JSON.stringify(k.id)}, ical: ${JSON.stringify(k.ical)}`), `TypeScript lacks ${k.id}`);
  }
});
