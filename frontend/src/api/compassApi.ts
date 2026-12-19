/**
 * @file compassApi.ts
 * @description Settings › Compass's calls (docs/api/compass.md): whether the suite's AI service is there and what it can do, the admins' address, token and feature switches (PATCH), and Test. Parsed without casts.
 * Used by: Settings › Compass.
 */
import { pb } from './client';
import { isRecord, str } from './parse';

export const COMPASS_FEATURES = ['gist', 'lines', 'replies', 'recipe'] as const;
export type CompassFeature = (typeof COMPASS_FEATURES)[number];

export interface CompassStatus {
  configured: boolean;
  /** Yard sets the address and token: Settings shows no fields for them. */
  managed: boolean;
  ready: boolean;
  loading: boolean;
  model: string;
  device: string;
  can: Record<CompassFeature, boolean>;
  /** For admins. */
  url: string;
  tokenSet: boolean;
  switches: Record<CompassFeature, boolean>;
}

export interface CompassTest {
  ok: boolean;
  message: string;
  version: string;
  device: string;
  model: string;
  loading: boolean;
  missing: string[];
}

function flags(data: unknown, fallback: boolean): Record<CompassFeature, boolean> {
  const d = isRecord(data) ? data : {};
  return Object.fromEntries(COMPASS_FEATURES.map((f) => [f, typeof d[f] === 'boolean' ? d[f] : fallback])) as Record<CompassFeature, boolean>;
}

export function parseCompassStatus(data: unknown): CompassStatus {
  const d = isRecord(data) ? data : {};
  return {
    configured: d.configured === true,
    managed: d.managed === true,
    ready: d.ready === true,
    loading: d.loading === true,
    model: str(d.model),
    device: str(d.device),
    can: flags(d.can, false),
    url: str(d.url),
    tokenSet: d.tokenSet === true,
    switches: flags(d.switches, true),
  };
}

export function parseCompassTest(data: unknown): CompassTest {
  const d = isRecord(data) ? data : {};
  const models = isRecord(d.models) ? d.models : {};
  return {
    ok: d.ok === true,
    message: str(d.message),
    version: str(d.version),
    device: str(d.device),
    model: str(models.text),
    loading: d.loading === true,
    missing: Array.isArray(d.missing) ? d.missing.filter((m): m is string => typeof m === 'string') : [],
  };
}

export async function getCompass(): Promise<CompassStatus> {
  return parseCompassStatus(await pb.send('/api/compass', { method: 'GET' }));
}

export async function patchCompass(patch: { url?: string; token?: string; switches?: Partial<Record<CompassFeature, boolean>> }): Promise<CompassStatus> {
  return parseCompassStatus(await pb.send('/api/compass', { method: 'PATCH', body: patch }));
}

export async function testCompass(given: { url?: string; token?: string } = {}): Promise<CompassTest> {
  return parseCompassTest(await pb.send('/api/compass/test', { method: 'POST', body: given }));
}
