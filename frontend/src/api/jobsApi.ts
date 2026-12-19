/**
 * @file jobsApi.ts
 * @description Follows a background job at `GET /api/jobs/{id}` (its state and how far it has come) until it ends.
 * Used by: Settings › People (the rebuild after a change of the household's time zone).
 */
import { pb } from './client';
import { isRecord, str } from './parse';

export interface JobProgress {
  state: 'pending' | 'running' | 'done' | 'failed';
  done: number;
  total: number;
  error: string;
}

const POLL_MS = 1000;

function parseJob(data: unknown): JobProgress {
  const d = isRecord(data) ? data : {};
  const state = d.state === 'done' || d.state === 'failed' || d.state === 'running' ? d.state : 'pending';
  return { state, done: typeof d.done === 'number' ? d.done : 0, total: typeof d.total === 'number' ? d.total : 0, error: str(d.error) };
}

/** Calls `onProgress` about once a second until the job is done (resolves) or failed (rejects). `isLive` false stops following quietly. */
export async function followJob(id: string, onProgress: (progress: JobProgress) => void, isLive: () => boolean = () => true): Promise<void> {
  while (isLive()) {
    const progress = parseJob(await pb.send(`/api/jobs/${encodeURIComponent(id)}`, { method: 'GET' }));
    onProgress(progress);
    if (progress.state === 'failed') throw new Error(progress.error || 'The job failed');
    if (progress.state === 'done') return;
    await new Promise((resolve) => setTimeout(resolve, POLL_MS));
  }
}
