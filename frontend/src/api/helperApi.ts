/**
 * @file helperApi.ts
 * @description The typed client of docs/api/care.md for check-ins and the asks to contacts: check-ins and undoing one (only the queue sender sends them now), "Ask Opa" on a handoff, and the e-mailed answer link (read and answered without signing in). An answer that is not the shape of its endpoint is an error.
 * Used by: the event panel and its menus, the queue sender and the answer page.
 */
import { ClientResponseError } from 'pocketbase';
import { pb } from './client';
import type { AnswerQuestion } from './helperTypes';
import { isRecord } from './parse';

const text = (value: unknown): string => (typeof value === 'string' ? value : '');

/** I have them: checks the legs in (an adult, for any leg). `at` is when it happened, for a check-in that waited on the phone. */
export async function checkIn(legs: string[], at?: string): Promise<void> {
  await pb.send('/api/care/handoffs/done', { method: 'POST', body: { legs, ...(at ? { at } : {}) } });
}

/** Takes a check-in back. */
export async function undoCheckIn(legs: string[]): Promise<void> {
  await pb.send('/api/care/handoffs/done', { method: 'DELETE', body: { legs } });
}

/** "Ask Opa" on a handoff nobody holds. */
export async function askHandoff(to: string[], legs: string[], note?: string): Promise<void> {
  await pb.send('/api/care/asks', { method: 'POST', body: { to, kind: 'handoff', legs, ...(note ? { text: note } : {}) } });
}

/** True for the `409` of an ask that someone else answered (or the asker withdrew). */
export function isAnswered(error: unknown): boolean {
  return error instanceof ClientResponseError && error.status === 409;
}

/** The question behind an e-mailed answer link; null when the link is unknown, used or past its day. */
export async function getAnswerQuestion(token: string): Promise<AnswerQuestion | null> {
  let data: unknown;
  try {
    data = await pb.send(`/api/care/answers/${encodeURIComponent(token)}`, { method: 'GET' });
  } catch (error) {
    if (error instanceof ClientResponseError && (error.status === 404 || error.status === 410)) return null;
    throw error;
  }
  if (!isRecord(data) || typeof data.text !== 'string') throw new Error('The answer link answered in a shape this app does not know');
  const state = data.state === 'yes' || data.state === 'no' || data.state === 'withdrawn' ? data.state : 'asked';
  const answers = Array.isArray(data.answers) ? data.answers.filter((a): a is 'yes' | 'no' => a === 'yes' || a === 'no') : [];
  return { text: data.text, from: isRecord(data.from) ? text(data.from.name) : '', state, answers };
}

/** Answers through the link. It works once: a second answer is a `409` or `404`. */
export async function postAnswer(token: string, answer: 'yes' | 'no'): Promise<void> {
  await pb.send(`/api/care/answers/${encodeURIComponent(token)}`, { method: 'POST', body: { answer } });
}
