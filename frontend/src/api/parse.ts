/**
 * @file parse.ts
 * @description Reads the server's JSON into typed people and households without casts: a field of the wrong type falls back to its empty value, so one odd record never breaks a screen.
 * Used by: householdApi, setupApi and invitationsApi.
 */
import { HUES, QUICK_ACTION_IDS, ROLES, type Hue, type Household, type Person, type QuickActionChoice, type QuickActionId, type Role } from './types';

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function str(value: unknown, fallback = ''): string {
  return typeof value === 'string' ? value : fallback;
}

function hueOf(value: unknown): Hue {
  return HUES.find((hue) => hue === value) ?? 'gray';
}

function roleOf(value: unknown): Role {
  return ROLES.find((role) => role === value) ?? 'adult';
}

function actionOf(value: unknown): QuickActionId | null {
  return QUICK_ACTION_IDS.find((id) => id === value) ?? null;
}

/** A person's quick actions, or undefined when they have not chosen (or the value does not read): the app's defaults then. Unknown ids are dropped, and the tray keeps four at most, each once. */
function parseQuickActions(value: unknown): QuickActionChoice | undefined {
  if (!isRecord(value)) return undefined;
  const hover = Array.isArray(value.hover) ? value.hover.map(actionOf).filter((id): id is QuickActionId => id !== null) : [];
  return { hover: [...new Set(hover)].slice(0, 4), swipeRight: actionOf(value.swipeRight), swipeLeft: actionOf(value.swipeLeft) };
}

export function parsePerson(data: unknown): Person {
  const d = isRecord(data) ? data : {};
  const name = str(d.name);
  const quickActions = parseQuickActions(d.quickActions);
  return {
    id: str(d.id),
    name,
    initial: str(d.initial) || name.charAt(0).toUpperCase(),
    hue: hueOf(d.hue),
    role: roleOf(d.role),
    admin: d.admin === true,
    ...(d.owner === true ? { owner: true } : {}),
    email: str(d.email),
    hasSignIn: d.hasSignIn === true,
    birthDate: str(d.birthDate),
    schoolGroup: str(d.schoolGroup),
    ...(quickActions ? { quickActions } : {}),
  };
}

export function parseHousehold(data: unknown): Household {
  const d = isRecord(data) ? data : {};
  return {
    id: str(d.id),
    name: str(d.name),
    timeZone: str(d.timeZone),
    weekStart: d.weekStart === 'sunday' ? 'sunday' : 'monday',
    people: Array.isArray(d.people) ? d.people.map(parsePerson) : [],
  };
}
