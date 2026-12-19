/**
 * @file devicesTypes.ts
 * @description The shapes of docs/api/devices.md (device passwords) and of the visibility endpoints of docs/api/calendars.md (who sees a calendar at which level, and the day preview). Hand-written from the contracts.
 * Used by: the devices and visibility APIs, their fixtures, the devices store and the settings pages.
 */
import type { Level } from './davTypes';

export type DevicePlatform = 'ios' | 'macos' | 'android' | 'thunderbird' | 'other';
export type DeviceBooks = 'all' | 'family' | 'mine';
export type DeviceClient = 'ios' | 'macos' | 'davx5' | 'thunderbird' | 'other' | '';

export interface Device {
  id: string;
  name: string;
  platform: DevicePlatform;
  books: DeviceBooks;
  created: string;
  /** Empty until the device signs in. */
  lastSeenAt: string;
  lastClient: DeviceClient;
  /** Empty while the device is live. */
  revokedAt: string;
  /** The id of the device whose Only mine row this is (Apple devices), or empty. */
  companion: string;
}

export interface DeviceInput {
  name: string;
  platform: DevicePlatform;
  books?: DeviceBooks;
}

export interface DeviceQr {
  kind: 'apple-profile' | 'davx5' | 'url';
  text: string;
}

/** The answer of `POST /api/devices`: the secret is in it once. */
export interface CreatedDevice {
  device: Device;
  username: string;
  password: string;
  server: string;
  qr: DeviceQr;
  profileUrl: string;
}

/** A row of `GET /api/household/devices` (admins). */
export interface HouseholdDevice {
  user: string;
  id: string;
  name: string;
  platform: DevicePlatform;
  lastSeenAt: string;
  lastClient: DeviceClient;
}

export interface Viewer {
  /** `user:<id>`, `role:kid`, `role:adult`, or a later kind. */
  viewer: string;
  label: string;
  members: string[];
  level: Level;
  from: 'rule' | 'owner-default' | 'default';
  /** The highest level this viewer can have. */
  cap: Level;
  /** False for a row that cannot be set; the server sends true for every row. */
  available: boolean;
}

export interface CollectionVisibility {
  collection: string;
  leaveOut: boolean;
  viewers: Viewer[];
}

export interface VisibilityChange {
  leaveOut?: boolean;
  rules: Array<{ viewer: string; level: Level | null }>;
}

/** One instance as a viewer sees it in the preview. */
export interface PreviewInstance {
  objectId: string;
  start: string;
  end: string;
  allDay: boolean;
  summary: string;
  /** At Busy + place the server reduces it to `online`, `office` or `out`. */
  location?: string;
  for?: string[];
  level: Level;
  notes?: string;
}

export interface PreviewColumn {
  viewer: string;
  label: string;
  instances: PreviewInstance[];
}

export interface VisibilityPreview {
  date: string;
  columns: PreviewColumn[];
}
