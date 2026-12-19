/**
 * @file draftWords.ts
 * @description What a draft says about itself without opening it: the reply draft in progress for a thread (one per thread: a second Reply resumes it, a Forward is its own), and a preview of what the person wrote (not the quoted original, the forwarded block, the signature or a picture's placeholder).
 * Used by: replyStart (resume), the thread's reply foot and the Drafts page.
 */
import type { Draft } from '@/api/composeTypes';

/** The reply or reply-all draft already started for `thread`, newest saved first; a forward or a new mail is not one. */
export function replyDraftOf(drafts: readonly Draft[], thread: string): Draft | null {
  if (!thread) return null;
  const mine = drafts.filter((d) => d.thread === thread && (d.kind === 'reply' || d.kind === 'reply-all') && !d.untouched);
  mine.sort((a, b) => (a.savedAt < b.savedAt ? 1 : a.savedAt > b.savedAt ? -1 : 0));
  return mine[0] ?? null;
}

const QUOTE_START = [/^>/, /^On .+ wrote:$/, /^-{3,} ?Forwarded message ?-{3,}$/, /^-- ?$/];

/** What the person wrote in a draft's plain text, to show in a list: the lines before the quote, the forwarded block or the signature, pictures left out, in one line of at most `max` letters. */
export function draftPreview(text: string, max = 140): string {
  const written: string[] = [];
  for (const line of text.split('\n')) {
    const bare = line.trim();
    if (QUOTE_START.some((pattern) => pattern.test(bare === '--' ? '-- ' : line.startsWith('-- ') ? '-- ' : bare))) break;
    written.push(line);
  }
  const clean = written.join(' ').replace(/\[picture(?:: [^\]]*)?\]/g, ' ').replace(/\s+/g, ' ').trim();
  return clean.length > max ? clean.slice(0, max) : clean;
}
