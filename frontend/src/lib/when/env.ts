/**
 * @file env.ts
 * @description What every matcher needs: the tokens, the context and the local "today" and "minutes since midnight"
 * derived from ctx.now in ctx.tz. Intl formatters are cached per zone because building one costs far more than the
 * parse itself.
 * Used by: index.ts, match/*.
 */
import { daysFromCivil } from './civil';
import type { Token } from './tokenize';
import type { WhenContext } from './types';

export interface Env {
  text: string;
  tokens: Token[];
  ctx: WhenContext;
  /** Local date of ctx.now, in days since 1970-01-01. */
  today: number;
  /** Local minutes since midnight of ctx.now. */
  nowMin: number;
  /** A typed entry line: a day and month with no year that passed in the last 45 days stays this year. */
  typed: boolean;
  /** First day of the viewed week when it is not the current week, else null. */
  view: number | null;
}

const formatters = new Map<string, Intl.DateTimeFormat>();

function formatter(tz: string): Intl.DateTimeFormat {
  let f = formatters.get(tz);
  if (!f) {
    f = new Intl.DateTimeFormat('en-US', { timeZone: tz, hourCycle: 'h23', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric' });
    formatters.set(tz, f);
  }
  return f;
}

export function makeEnv(text: string, tokens: Token[], ctx: WhenContext): Env {
  const parts: Record<string, number> = {};
  for (const p of formatter(ctx.tz).formatToParts(new Date(ctx.now))) if (p.type !== 'literal') parts[p.type] = Number(p.value);
  const today = daysFromCivil(parts.year ?? 1970, parts.month ?? 1, parts.day ?? 1);
  const vs = ctx.viewStart;
  const first = vs && /^\d{4}-\d{2}-\d{2}$/.test(vs) ? daysFromCivil(Number(vs.slice(0, 4)), Number(vs.slice(5, 7)), Number(vs.slice(8, 10))) : null;
  const view = first !== null && !(today >= first && today < first + 7) ? first : null;
  return { text, tokens, ctx, today, nowMin: (parts.hour ?? 0) * 60 + (parts.minute ?? 0), typed: true, view };
}
