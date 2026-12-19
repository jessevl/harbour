#!/usr/bin/env node
/**
 * @file gen-types.mjs
 * @description Generates the Go and TypeScript registry of Harbour's custom iCalendar and vCard properties from
 * shared/harbour-properties.json, and the kinds of care from shared/care-kinds.json, after validating each file against
 * its schema in shared/.
 *
 * Usage: node scripts/gen-types.mjs [--root <dir>] [--check]
 *   --root   repository root to read from and write to (default: the repo containing this script).
 *   --check  write nothing; exit 1 and name the files when the generated files differ from what the source produces.
 *            scripts/check-generated.sh runs this.
 *
 * A source that does not match the schema stops the run with exit code 1 and the JSON pointer of the first error.
 * A missing harbour-properties.json produces empty registries, so the repository builds before the file exists; a missing
 * care-kinds.json writes and checks no care files (scratch roots in tests have only the one they need). The schema is read
 * from <root>/shared, else from this repository's copy (scratch roots in tests have no schema of their own).
 *
 * Outputs (never edit them by hand; run `make gen`; shared/README.md lists what they hold):
 *   frontend/src/generated/props.ts
 *   backend/internal/props/generated.go
 *   frontend/src/generated/careKinds.ts
 *   backend/internal/care/kinds/generated.go
 *
 * Plain Node with no dependencies. The Go file is written in gofmt's form without running gofmt (one declaration per
 * line, struct fields aligned, literals on one line), so `gofmt -l` stays quiet.
 */
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { checkCareKinds, renderCareGo, renderCareTs } from './care-kinds-render.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const argv = process.argv.slice(2);
const rootArgIndex = argv.indexOf('--root');
const root = rootArgIndex > -1 ? path.resolve(argv[rootArgIndex + 1] ?? '') : path.resolve(here, '..');
const checkOnly = argv.includes('--check');

const sourcePath = path.join(root, 'shared/harbour-properties.json');
const schemaName = 'shared/harbour-properties.schema.json';
const careSourcePath = path.join(root, 'shared/care-kinds.json');
const careSchemaName = 'shared/care-kinds.schema.json';
const outputs = {
  ts: path.join(root, 'frontend/src/generated/props.ts'),
  go: path.join(root, 'backend/internal/props/generated.go'),
  careTs: path.join(root, 'frontend/src/generated/careKinds.ts'),
  careGo: path.join(root, 'backend/internal/care/kinds/generated.go'),
};

function fail(message) {
  console.error(`gen-types: ${message}`);
  process.exit(1);
}

// ---------------------------------------------------------------------------------------------------------------
// Validation: the subset of JSON Schema 2020-12 that the schema file uses.
// ---------------------------------------------------------------------------------------------------------------

function typeOf(v) {
  if (v === null) return 'null';
  if (Array.isArray(v)) return 'array';
  return typeof v;
}

/** Returns the first error as `{ pointer, message }`, or null. */
function validate(value, schema, rootSchema, pointer = '') {
  if (schema.$ref) {
    const target = schema.$ref.replace(/^#\//, '').split('/').reduce((node, key) => node?.[key], rootSchema);
    if (!target) return { pointer, message: `unresolved reference ${schema.$ref}` };
    return validate(value, target, rootSchema, pointer);
  }
  const t = typeOf(value);
  if (schema.type && schema.type !== t) return { pointer, message: `expected ${schema.type}, got ${t}` };
  if (schema.enum && !schema.enum.includes(value)) {
    return { pointer, message: `${JSON.stringify(value)} is not one of ${schema.enum.map((e) => JSON.stringify(e)).join(', ')}` };
  }
  if (t === 'string') {
    if (schema.minLength !== undefined && value.length < schema.minLength) return { pointer, message: `shorter than ${schema.minLength}` };
    if (schema.pattern && !new RegExp(schema.pattern).test(value)) return { pointer, message: `${JSON.stringify(value)} does not match ${schema.pattern}` };
  }
  if (t === 'array') {
    if (schema.minItems !== undefined && value.length < schema.minItems) return { pointer, message: `fewer than ${schema.minItems} items` };
    if (schema.uniqueItems && new Set(value.map((v) => JSON.stringify(v))).size !== value.length) return { pointer, message: 'items are not unique' };
    if (schema.items) {
      for (let i = 0; i < value.length; i++) {
        const err = validate(value[i], schema.items, rootSchema, `${pointer}/${i}`);
        if (err) return err;
      }
    }
  }
  if (t === 'object') {
    for (const key of schema.required ?? []) {
      if (!(key in value)) return { pointer, message: `missing required property ${key}` };
    }
    for (const [key, sub] of Object.entries(value)) {
      const def = schema.properties?.[key];
      if (def) {
        const err = validate(sub, def, rootSchema, `${pointer}/${key}`);
        if (err) return err;
      } else if (schema.additionalProperties === false) {
        return { pointer: `${pointer}/${key}`, message: 'property is not allowed' };
      }
    }
  }
  return null;
}

function readJson(file, what) {
  try {
    return JSON.parse(readFileSync(file, 'utf8'));
  } catch (err) {
    return fail(`cannot read ${what}: ${err.message}`);
  }
}

/** Reads a source file and stops the run with the JSON pointer of the first error when it does not match its schema. */
function readValidated(file, schemaFile) {
  const json = readJson(file, path.relative(root, file));
  const own = path.join(root, schemaFile);
  const schema = readJson(existsSync(own) ? own : path.join(here, '..', schemaFile), schemaFile);
  const err = validate(json, schema, schema);
  if (err) fail(`${path.relative(root, file)}: ${err.pointer === '' ? '(root)' : err.pointer}: ${err.message}`);
  return json;
}

function readSource() {
  if (!existsSync(sourcePath)) return { properties: [], parameters: [] };
  const json = readValidated(sourcePath, schemaName);
  return { properties: json.properties, parameters: json.parameters };
}

/** The kinds of care, or null when the repository has no care-kinds.json. */
function readCareKinds() {
  if (!existsSync(careSourcePath)) return null;
  const kinds = readValidated(careSourcePath, careSchemaName).kinds;
  const problem = checkCareKinds(kinds);
  if (problem) fail(`shared/care-kinds.json: ${problem}`);
  return kinds;
}

// ---------------------------------------------------------------------------------------------------------------
// Names
// ---------------------------------------------------------------------------------------------------------------

/** schoolGroup -> SchoolGroup; "SCHOOL-GROUP" -> SchoolGroup. */
function pascal(text) {
  const words = text.replace(/([a-z0-9])([A-Z])/g, '$1 $2').split(/[^A-Za-z0-9]+/).filter(Boolean);
  const out = words.map((w) => w[0].toUpperCase() + w.slice(1).toLowerCase()).join('');
  return /^[0-9]/.test(out) ? `N${out}` : out;
}

/** The TypeScript union types the README names; any other enum is `<Key>Value`. */
const ENUM_TYPE_NAMES = {
  role: 'HomeRole',
  auto: 'AutoKind',
};
const enumTypeName = (key) => ENUM_TYPE_NAMES[key] ?? `${pascal(key)}Value`;

/**
 * Builds the registry: properties with their Go and TS identifiers, the parameters of all properties (one entry per
 * parameter name), and every constant, checked for clashes.
 */
function build({ properties, parameters }) {
  const taken = new Map();
  const claim = (ident, what) => {
    if (taken.has(ident)) fail(`${what} and ${taken.get(ident)} produce the same constant name ${ident}`);
    taken.set(ident, what);
    return ident;
  };

  const props = properties.map((p) => ({ ...p, ident: claim(`Prop${pascal(p.key)}`, p.name) }));
  const keys = new Set();
  for (const p of props) {
    if (keys.has(p.key)) fail(`${p.name} reuses the key ${p.key}`);
    keys.add(p.key);
  }

  // Parameters of properties, once per name; the same name on two properties must mean the same values.
  const params = new Map();
  for (const p of props) {
    for (const prm of p.params ?? []) {
      const prev = params.get(prm.name);
      if (prev) {
        if (JSON.stringify(prev.enum ?? []) !== JSON.stringify(prm.enum ?? []) || prev.key !== prm.key) {
          fail(`${prm.name} is declared on ${prev.on[0]} and ${p.name} with different keys or values`);
        }
        prev.on.push(p.name);
      } else {
        params.set(prm.name, { ...prm, on: [p.name] });
      }
    }
  }
  for (const sp of parameters) {
    if (params.has(sp.name)) fail(`${sp.name} is both a property parameter and a standard-property parameter`);
    params.set(sp.name, { ...sp, standard: true });
  }

  const consts = []; // { ident, value, doc }
  for (const p of props) consts.push({ ident: p.ident, value: p.name, doc: `is ${p.name} on ${p.components.join(', ')}.` });
  const paramList = [...params.values()];
  for (const prm of paramList) {
    prm.ident = claim(`Param${pascal(prm.key)}`, prm.name);
    consts.push({ ident: prm.ident, value: prm.name, doc: `is the ${prm.name} parameter.` });
  }
  // Enum values: Go constants named <Key><Value>, and TypeScript unions.
  const enums = [];
  for (const p of props) {
    if (p.enum) enums.push({ typeName: enumTypeName(p.key), prefix: pascal(p.key), values: p.enum, of: p.name });
  }
  for (const prm of paramList) {
    if (prm.enum) enums.push({ typeName: enumTypeName(prm.key), prefix: pascal(prm.key), values: prm.enum, of: prm.name });
  }
  const seenTypes = new Map();
  const uniqueEnums = [];
  for (const e of enums) {
    const prev = seenTypes.get(e.typeName);
    if (prev) {
      if (JSON.stringify(prev.values) !== JSON.stringify(e.values)) fail(`${prev.of} and ${e.of} give the type ${e.typeName} different values`);
      continue;
    }
    seenTypes.set(e.typeName, e);
    uniqueEnums.push(e);
    for (const v of e.values) consts.push({ ident: claim(`${e.prefix}${pascal(v)}`, `${e.of} value ${v}`), value: v, doc: `is the value ${v} of ${e.of}.` });
  }
  return { props, params: paramList, consts, enums: uniqueEnums };
}

// ---------------------------------------------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------------------------------------------

const HEADER = 'Code generated by scripts/gen-types.mjs from shared/harbour-properties.json; DO NOT EDIT. Run `make gen`.';
const q = (s) => JSON.stringify(s);

const goStrings = (list) => (list && list.length ? `[]string{${list.map(q).join(', ')}}` : 'nil');

function goStruct(name, fields) {
  const width = Math.max(...fields.map(([n]) => n.length));
  return [`type ${name} struct {`, ...fields.map(([n, t]) => `\t${n.padEnd(width)} ${t}`), '}'];
}

function renderGo(reg) {
  const lines = [`// ${HEADER}`, '', "// Package props holds Harbour's custom iCalendar and vCard properties: their names and the registry behind them.", 'package props', '', 'import "strings"', ''];
  for (const c of reg.consts) lines.push(`// ${c.ident} ${c.doc}`, `const ${c.ident} = ${q(c.value)}`, '');

  lines.push('// Param describes one parameter of a custom property.');
  lines.push(...goStruct('Param', [['Name', 'string'], ['Key', 'string'], ['ValueType', 'string'], ['Ref', 'string'], ['Enum', '[]string'], ['Default', 'string'], ['Required', 'bool'], ['Meaning', 'string']]), '');
  lines.push('// Property describes one custom property.');
  lines.push(
    ...goStruct('Property', [
      ['Name', 'string'], ['Key', 'string'], ['Components', '[]string'], ['ValueType', 'string'], ['List', 'bool'], ['Repeats', 'bool'], ['Ref', 'string'],
      ['Enum', '[]string'], ['Params', '[]Param'], ['Level', 'string'], ['Meaning', 'string'],
    ]),
    '',
  );
  lines.push('// StandardParam describes an X-HARBOUR-* parameter that sits on a standard property, such as EXDATE.');
  lines.push(...goStruct('StandardParam', [['Name', 'string'], ['Key', 'string'], ['On', '[]string'], ['ValueType', 'string'], ['Enum', '[]string'], ['Meaning', 'string']]), '');

  const goParam = (p) =>
    `{Name: ${q(p.name)}, Key: ${q(p.key)}, ValueType: ${q(p.valueType)}, Ref: ${q(p.ref ?? '')}, Enum: ${goStrings(p.enum)}, Default: ${q(p.default ?? '')}, Required: ${p.required}, Meaning: ${q(p.meaning)}}`;
  lines.push('// All lists every custom property, in the order of the source file.');
  if (reg.props.length === 0) lines.push('var All = []Property{}');
  else {
    lines.push('var All = []Property{');
    for (const p of reg.props) {
      const params = p.params?.length ? `[]Param{${p.params.map(goParam).join(', ')}}` : 'nil';
      lines.push(
        `\t{Name: ${q(p.name)}, Key: ${q(p.key)}, Components: ${goStrings(p.components)}, ValueType: ${q(p.valueType)}, List: ${p.list}, Repeats: ${p.repeats}, Ref: ${q(p.ref)}, Enum: ${goStrings(p.enum)}, Params: ${params}, Level: ${q(p.level)}, Meaning: ${q(p.meaning)}},`,
      );
    }
    lines.push('}');
  }
  lines.push('', '// Parameters lists the X-HARBOUR-* parameters of standard properties.');
  const standard = reg.params.filter((p) => p.standard);
  if (standard.length === 0) lines.push('var Parameters = []StandardParam{}');
  else {
    lines.push('var Parameters = []StandardParam{');
    for (const p of standard) {
      lines.push(
        `\t{Name: ${q(p.name)}, Key: ${q(p.key)}, On: ${goStrings(p.on)}, ValueType: ${q(p.valueType)}, Enum: ${goStrings(p.enum)}, Meaning: ${q(p.meaning)}},`,
      );
    }
    lines.push('}');
  }
  lines.push(
    '',
    '// IsHarbour reports whether the name is in the X-HARBOUR-* namespace, so a property added later is still carried over.',
    'func IsHarbour(name string) bool {',
    '\treturn len(name) >= 10 && strings.EqualFold(name[:10], "X-HARBOUR-")',
    '}',
  );
  return `${lines.join('\n')}\n`;
}

const tsStrings = (list) => `[${(list ?? []).map(q).join(', ')}]`;

function renderTs(reg) {
  const lines = [`/* ${HEADER} */`, '', "/** The names of Harbour's custom iCalendar and vCard properties. */"];
  if (reg.props.length === 0) {
    lines.push('export const PROPS = {} as const;', '', '/** The same names by the key the JSON API uses. */', 'export const PROP_BY_KEY = {} as const;', '', 'export type PropName = never;', '');
  } else {
    lines.push('export const PROPS = {');
    for (const p of reg.props) lines.push(`  ${p.ident.replace(/^Prop/, '')}: ${q(p.name)},`);
    lines.push('} as const;', '', '/** The same names by the key the JSON API uses. */', 'export const PROP_BY_KEY = {');
    for (const p of reg.props) lines.push(`  ${p.key}: ${q(p.name)},`);
    lines.push('} as const;', '', 'export type PropName = (typeof PROPS)[keyof typeof PROPS];', '');
  }
  lines.push('/** Parameters of custom properties, and X-HARBOUR-* parameters of standard ones. */');
  if (reg.params.length === 0) lines.push('export const PARAMS = {} as const;', '');
  else {
    lines.push('export const PARAMS = {');
    for (const p of reg.params) lines.push(`  ${p.ident.replace(/^Param/, '')}: ${q(p.name)},`);
    lines.push('} as const;', '');
  }
  for (const e of reg.enums) lines.push(`/** The values of ${e.of}. */`, `export type ${e.typeName} = ${e.values.map(q).join(' | ')};`, '');

  lines.push('export interface ParamDef {', '  name: string;', '  key: string;', '  valueType: string;', '  ref: string;', '  enum: readonly string[];', '  default: string;', '  required: boolean;', '  meaning: string;', '}', '');
  lines.push(
    'export interface PropertyDef {', '  name: string;', '  key: string;', '  components: readonly string[];', '  valueType: string;', '  list: boolean;', '  repeats: boolean;', '  ref: string;',
    '  enum: readonly string[];', '  params: readonly ParamDef[];', '  level: string;', '  meaning: string;', '}', '',
  );
  lines.push('export interface StandardParamDef {', '  name: string;', '  key: string;', '  on: readonly string[];', '  valueType: string;', '  enum: readonly string[];', '  meaning: string;', '}', '');
  const tsParam = (p) =>
    `{ name: ${q(p.name)}, key: ${q(p.key)}, valueType: ${q(p.valueType)}, ref: ${q(p.ref ?? '')}, enum: ${tsStrings(p.enum)}, default: ${q(p.default ?? '')}, required: ${p.required}, meaning: ${q(p.meaning)} }`;
  lines.push('/** Every custom property, in the order of the source file. */');
  if (reg.props.length === 0) lines.push('export const PROPERTIES: readonly PropertyDef[] = [];');
  else {
    lines.push('export const PROPERTIES: readonly PropertyDef[] = [');
    for (const p of reg.props) {
      lines.push(
        `  { name: ${q(p.name)}, key: ${q(p.key)}, components: ${tsStrings(p.components)}, valueType: ${q(p.valueType)}, list: ${p.list}, repeats: ${p.repeats}, ref: ${q(p.ref)}, enum: ${tsStrings(p.enum)}, params: [${(p.params ?? []).map(tsParam).join(', ')}], level: ${q(p.level)}, meaning: ${q(p.meaning)} },`,
      );
    }
    lines.push('];');
  }
  lines.push('', '/** The X-HARBOUR-* parameters of standard properties (EXDATE and others). */');
  const standard = reg.params.filter((p) => p.standard);
  if (standard.length === 0) lines.push('export const PARAMETERS: readonly StandardParamDef[] = [];');
  else {
    lines.push('export const PARAMETERS: readonly StandardParamDef[] = [');
    for (const p of standard) {
      lines.push(
        `  { name: ${q(p.name)}, key: ${q(p.key)}, on: ${tsStrings(p.on)}, valueType: ${q(p.valueType)}, enum: ${tsStrings(p.enum)}, meaning: ${q(p.meaning)} },`,
      );
    }
    lines.push('];');
  }
  return `${lines.join('\n')}\n`;
}

// ---------------------------------------------------------------------------------------------------------------

const registry = build(readSource());
const careKinds = readCareKinds();
const files = [
  [outputs.go, renderGo(registry)],
  [outputs.ts, renderTs(registry)],
  ...(careKinds ? [[outputs.careGo, renderCareGo(careKinds)], [outputs.careTs, renderCareTs(careKinds)]] : []),
];

if (checkOnly) {
  const stale = files.filter(([file, text]) => !existsSync(file) || readFileSync(file, 'utf8') !== text).map(([file]) => path.relative(root, file));
  if (stale.length) {
    console.error(`gen-types: stale or missing: ${stale.join(', ')}`);
    process.exit(1);
  }
  console.log(`gen-types: ${files.length} generated files are up to date (${registry.props.length} properties, ${careKinds?.length ?? 0} care kinds)`);
} else {
  for (const [file, text] of files) {
    mkdirSync(path.dirname(file), { recursive: true });
    writeFileSync(file, text);
  }
  console.log(`gen-types: wrote ${files.length} files (${registry.props.length} properties, ${careKinds?.length ?? 0} care kinds)`);
}
