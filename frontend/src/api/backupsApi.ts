/**
 * @file backupsApi.ts
 * @description The typed client of docs/api/backups.md: the server's backups (PocketBase's own), a backup made now, a one-time download link, removal and the nightly schedule. Every answer is parsed without casts.
 * Used by: Settings, Backups.
 */
import { pb } from './client';
import { isRecord, str } from './parse';

export interface BackupFile {
  key: string;
  size: number;
  /** ISO time. */
  modified: string;
  /** A nightly backup; only those count against the kept number. */
  auto: boolean;
}

export interface BackupSchedule {
  enabled: boolean;
  keep: number;
  /** Set in PocketBase's dashboard to something other than once a night. */
  custom: boolean;
}

export interface BackupsView {
  backups: BackupFile[];
  /** The backup under way and how many bytes of it are written, or null. */
  making: { name: string; bytes: number } | null;
  /** Why the last backup made from Harbour failed; empty when it worked. */
  failed: string;
  schedule: BackupSchedule;
  /** The owner's name: the one person who may download, remove and schedule backups. */
  owner: string;
  canManage: boolean;
}

function num(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) ? value : 0;
}

function parseBackup(data: unknown): BackupFile {
  const d = isRecord(data) ? data : {};
  return { key: str(d.key), size: num(d.size), modified: str(d.modified), auto: d.auto === true };
}

function parseSchedule(data: unknown): BackupSchedule {
  const d = isRecord(data) ? data : {};
  return { enabled: d.enabled === true, keep: num(d.keep) || 7, custom: d.custom === true };
}

export function parseBackupsView(data: unknown): BackupsView {
  const d = isRecord(data) ? data : {};
  const list: unknown[] = Array.isArray(d.backups) ? d.backups : [];
  const making = isRecord(d.making) ? { name: str(d.making.name), bytes: num(d.making.bytes) } : null;
  return {
    backups: list.map(parseBackup).filter((b) => b.key !== ''),
    making,
    failed: str(d.failed),
    schedule: parseSchedule(d.schedule),
    owner: str(d.owner),
    canManage: d.canManage === true,
  };
}

export async function getBackups(): Promise<BackupsView> {
  return parseBackupsView(await pb.send('/api/server/backups', { method: 'GET' }));
}

/** Starts a backup; it is made in the background (follow `making` in getBackups). */
export async function makeBackup(): Promise<void> {
  await pb.send('/api/server/backups', { method: 'POST' });
}

export async function deleteBackup(key: string): Promise<void> {
  await pb.send(`/api/server/backups/${encodeURIComponent(key)}`, { method: 'DELETE' });
}

/** A link that downloads the backup once, within a minute. */
export async function backupLink(key: string): Promise<string> {
  const data: unknown = await pb.send(`/api/server/backups/${encodeURIComponent(key)}/link`, { method: 'POST' });
  return isRecord(data) ? str(data.url) : '';
}

export async function setBackupSchedule(enabled: boolean, keep: number): Promise<BackupSchedule> {
  return parseSchedule(await pb.send('/api/server/backups/schedule', { method: 'PUT', body: { enabled, keep } }));
}
