/**
 * @file composeSave.ts
 * @description Saving the open draft (compose.md, "Saving" and "Two people on one draft"): 600 ms after the last key, one save at a time, the account's Drafts folder five seconds later (by the server). A save that fails is tried again after 2, 5, 15 and 30 seconds and then every minute. A save from an old version (the other adult saved a Home mailbox draft meanwhile) is merged field by field against the version both started from (lib/draftMerge): what only one side changed is kept, and where both changed a field the server's version stays on screen, the editor opens it again and the conflict notice offers this device's version back. While the draft is open its account's realtime topic is followed, so a newer version saved elsewhere is shown at once when nothing here waits to be saved. A page that closes with something unsaved asks first. Every change is also kept sealed on the device 250 ms later (sync/mail/deviceDrafts) and removed once the server has acknowledged that exact version; opening the draft again restores a kept state the server has not got and sends it through the same merge.
 * Used by: the compose store.
 */
import { getDraft, saveDraft, subscribeDraftVersions, type SaveResult } from '@/api/composeApi';
import type { Draft } from '@/api/composeTypes';
import { dropLocalDraft, keepLocalDraft, type LocalDraft } from '@/sync/mail/deviceDrafts';
import { DRAFT_FIELDS, fieldsOf, mergeDraft, sameField, type DraftField, type DraftFields, type MergeBase } from '@/lib/draftMerge';

export const SAVE_MS = 600;
/** How long after a change the device's copy is written. */
export const KEEP_MS = 250;
/** The waits before a failed save is tried again; the last repeats. */
export const RETRY_MS: readonly number[] = [2_000, 5_000, 15_000, 30_000, 60_000];
/** Stale answers in a row before a save counts as failed (and is tried again later). */
const MAX_STALE = 3;

export type SaveState = 'saved' | 'dirty' | 'saving' | 'failed';

/** Both sides changed the same fields: the server's version is shown, and this device's is kept to give back. */
export interface DraftConflict {
  draft: string;
  /** The user id of who saved the other version (the draft's writer for an older draft). */
  by: string;
  fields: DraftField[];
  mine: Partial<DraftFields>;
  theirs: Partial<DraftFields>;
  showing: 'theirs' | 'mine';
}

/** The part of the compose store the saver reads and writes. */
export interface SaveSlice {
  draft: Draft | null;
  status: 'idle' | 'loading' | 'ready' | 'missing';
  save: SaveState;
  /** Counts the times the body was replaced from outside the editor; the editor opens it again on a change. */
  bodyEpoch: number;
  conflict: DraftConflict | null;
}

export interface Saver {
  /** A draft was opened: it is the version both sides start from, and its account is followed. */
  opened: (draft: Draft) => void;
  /** The person changed fields: saved 600 ms after the last change. */
  edit: (patch: Partial<Draft>) => void;
  /** Saves what waits now, once at a time; resolves when it saved or failed. */
  flush: () => Promise<void>;
  /** Runs a change the server makes to the draft outside a save (an attachment): no save runs meanwhile, and the version it leaves is taken when it was the only change since this device's version, so the next save is not stale (a 409 in the console). */
  mutate: <T>(change: () => Promise<{ version: number; value: T }>) => Promise<T>;
  /** Shows the other side of the conflict (this device's version or the server's) and saves it like an edit. */
  swapConflict: () => void;
  /** Puts back what this device kept of the draft and the server does not have (a reload, a crash); call right after `opened`, with what `loadLocalDraft` returned. */
  restore: (server: Draft, local: LocalDraft | undefined) => void;
  /** Removes this device's copy of a draft (discarded, gone, or the person chose to lose the text). */
  forget: (id: string) => Promise<void>;
  /** Lets go of the draft: timers, the topic, the page guard. */
  stop: () => void;
}

function pick(from: DraftFields, keys: readonly DraftField[]): Partial<DraftFields> {
  const out: Partial<DraftFields> = {};
  for (const key of keys) Object.assign(out, { [key]: from[key] });
  return out;
}

export function createSaver(get: () => SaveSlice, set: (patch: Partial<SaveSlice>, action: string) => void): Saver {
  let saveTimer: ReturnType<typeof setTimeout> | null = null;
  let retryTimer: ReturnType<typeof setTimeout> | null = null;
  let providerTimer: ReturnType<typeof setTimeout> | null = null;
  let retries = 0;
  /** Counts the person's changes; a save that started before the last change leaves the draft dirty. */
  let rev = 0;
  let inflight: Promise<void> | null = null;
  let base: MergeBase | null = null;
  /** The account the server holds the open draft under. */
  let savedAccount = '';
  let unfollow: (() => void) | null = null;
  let followed = '';
  let keepTimer: ReturnType<typeof setTimeout> | null = null;
  /** A draft whose copy was removed on purpose (discarded, or the person chose to lose the text): not kept again until it is opened. */
  let dropped = '';
  /** Writes to the device's copy happen one after another, so a removal is never overtaken by a late write. */
  let disk: Promise<unknown> = Promise.resolve();
  const onDisk = (work: () => Promise<void>): Promise<void> => {
    const next = disk.then(work, work);
    disk = next;
    return next;
  };

  /** Keeps the draft on screen on the device now, unless the server has it all. */
  const keepNow = () => {
    if (keepTimer) clearTimeout(keepTimer);
    keepTimer = null;
    const d = get().draft;
    if (!d || !base || d.id === dropped || get().save === 'saved') return;
    const copy: LocalDraft = { fields: fieldsOf(d), version: d.version, base };
    void onDisk(() => keepLocalDraft(d.id, copy));
  };
  const keepSoon = () => {
    if (keepTimer) clearTimeout(keepTimer);
    keepTimer = setTimeout(keepNow, KEEP_MS);
  };
  const forget = (id: string): Promise<void> => {
    if (keepTimer) clearTimeout(keepTimer);
    keepTimer = null;
    return onDisk(() => dropLocalDraft(id));
  };

  const clearTimers = () => {
    for (const timer of [saveTimer, retryTimer, providerTimer]) if (timer) clearTimeout(timer);
    saveTimer = null;
    retryTimer = null;
    providerTimer = null;
  };

  const schedule = (ms = SAVE_MS) => {
    if (saveTimer) clearTimeout(saveTimer);
    saveTimer = setTimeout(() => void flush(), ms);
  };

  const clean = () => get().save === 'saved' && inflight === null;

  const guard = (event: BeforeUnloadEvent) => {
    if (get().draft && get().save !== 'saved') event.preventDefault();
  };

  const follow = (account: string) => {
    if (account === followed) return;
    unfollow?.();
    followed = account;
    unfollow = account ? subscribeDraftVersions(account, onVersions) : null;
  };

  /** A newer version saved elsewhere: shown at once when nothing here waits; else the next save merges it. A draft gone elsewhere (sent or discarded) closes when nothing here would be lost. */
  function onVersions(versions: Record<string, number>) {
    const d = get().draft;
    const v = d ? versions[d.id] : undefined;
    if (!d || v === undefined || !clean()) return;
    if (v === 0) {
      stop();
      void forget(d.id);
      set({ draft: null, status: 'missing', conflict: null }, 'goneElsewhere');
      return;
    }
    if (v <= d.version) return;
    void getDraft(d.id).then(
      (fresh) => {
        const now = get().draft;
        if (!now || now.id !== fresh.id || fresh.version <= now.version || !clean()) return;
        base = { server: fieldsOf(fresh), local: fieldsOf(fresh) };
        savedAccount = fresh.account;
        follow(fresh.account);
        set({ draft: fresh, ...(fresh.body.html !== now.body.html ? { bodyEpoch: get().bodyEpoch + 1 } : {}) }, 'refreshed');
      },
      () => undefined,
    );
  }

  /** Merges the server's newer draft into the one on screen; true when nothing of this device's is left to save. */
  const merge = (server: Draft): boolean => {
    const now = get().draft;
    if (!now) return true;
    const local = fieldsOf(now);
    const m = mergeDraft(base ?? { server: fieldsOf(server), local }, local, fieldsOf(server));
    base = m.base;
    savedAccount = server.account;
    const conflict: DraftConflict | null =
      m.conflicts.length > 0 ? { draft: now.id, by: server.savedBy || server.writer, fields: m.conflicts, mine: m.mine, theirs: pick(fieldsOf(server), m.conflicts), showing: 'theirs' } : get().conflict;
    set(
      {
        draft: { ...now, ...m.fields, version: server.version, savedAt: server.savedAt, providerSavedAt: server.providerSavedAt, savedBy: server.savedBy, untouched: server.untouched, attachments: server.attachments },
        conflict,
        ...(m.taken.includes('body') ? { bodyEpoch: get().bodyEpoch + 1 } : {}),
      },
      'merged',
    );
    follow(server.account);
    return DRAFT_FIELDS.every((key) => sameField(m.fields[key], server[key]));
  };

  const run = async (id: string): Promise<void> => {
    try {
      let current = get().draft;
      if (!current || current.id !== id) return;
      let mine = rev;
      let sent = fieldsOf(current);
      const accountBefore = savedAccount;
      let result: SaveResult = await saveDraft(id, { ...sent, version: current.version });
      for (let i = 0; result.status === 'stale'; i++) {
        if (get().draft?.id !== id) return;
        if (i === MAX_STALE) throw new Error('the draft keeps changing elsewhere');
        const server = result.draft;
        mine = rev;
        if (merge(server)) {
          // The server already holds everything this device has: nothing to send again.
          sent = fieldsOf(server);
          result = { status: 'saved', draft: server };
          break;
        }
        current = get().draft;
        if (!current) return;
        sent = fieldsOf(current);
        result = await saveDraft(id, { ...sent, version: current.version });
      }
      const now = get().draft;
      if (!now || now.id !== id) return;
      retries = 0;
      // A new From swaps an untouched signature on the server; with nothing typed since, the editor takes the new body.
      const rewritten = sent.account !== accountBefore && mine === rev && result.draft.body.html !== sent.body.html;
      savedAccount = result.draft.account;
      base = { server: fieldsOf(result.draft), local: rewritten ? { ...sent, body: result.draft.body } : sent };
      set(
        {
          draft: { ...now, version: result.draft.version, savedAt: result.draft.savedAt, providerSavedAt: result.draft.providerSavedAt, savedBy: result.draft.savedBy, untouched: result.draft.untouched, ...(rewritten ? { body: result.draft.body } : {}) },
          save: mine === rev ? 'saved' : 'dirty',
          ...(rewritten ? { bodyEpoch: get().bodyEpoch + 1 } : {}),
        },
        'saved',
      );
      // The server has this exact version when nothing was typed since: the device's copy has done its work.
      if (mine === rev) void forget(id);
      else keepNow();
      follow(result.draft.account);
      if (providerTimer) clearTimeout(providerTimer);
      // The provider's copy follows five seconds after the last save; ask once for the moment it moved.
      providerTimer = setTimeout(() => {
        void getDraft(id).then(
          (fresh) => {
            const cur = get().draft;
            if (cur && cur.id === fresh.id) set({ draft: { ...cur, providerSavedAt: fresh.providerSavedAt } }, 'provider');
          },
          () => undefined,
        );
      }, 6500);
    } catch {
      if (get().draft?.id !== id) return;
      set({ save: 'failed' }, 'saveFailed');
      keepNow();
      const wait = RETRY_MS[Math.min(retries, RETRY_MS.length - 1)] ?? 60_000;
      retries += 1;
      if (retryTimer) clearTimeout(retryTimer);
      retryTimer = setTimeout(() => void flush(), wait);
    }
  };

  async function flush(): Promise<void> {
    if (saveTimer) clearTimeout(saveTimer);
    if (retryTimer) clearTimeout(retryTimer);
    saveTimer = null;
    retryTimer = null;
    while (inflight) await inflight;
    const start = get().draft;
    if (!start || get().save === 'saved') return;
    set({ save: 'saving' }, 'saving');
    inflight = run(start.id).finally(() => {
      inflight = null;
    });
    await inflight;
    if (get().save === 'dirty') schedule();
  }

  function stop() {
    if (keepTimer) keepNow();
    clearTimers();
    unfollow?.();
    unfollow = null;
    followed = '';
    base = null;
    retries = 0;
    if (typeof window !== 'undefined') window.removeEventListener('beforeunload', guard);
  }

  return {
    opened: (draft) => {
      dropped = '';
      clearTimers();
      rev = 0;
      retries = 0;
      base = { server: fieldsOf(draft), local: fieldsOf(draft) };
      savedAccount = draft.account;
      follow(draft.account);
      if (typeof window !== 'undefined') window.addEventListener('beforeunload', guard);
    },
    edit: (patch) => {
      const d = get().draft;
      if (!d) return;
      rev += 1;
      set({ draft: { ...d, ...patch }, save: 'dirty' }, 'edit');
      schedule();
      keepSoon();
    },
    flush,
    mutate: async (change) => {
      while (inflight) await inflight;
      let release: () => void = () => undefined;
      inflight = new Promise<void>((resolve) => {
        release = resolve;
      });
      try {
        const done = await change();
        const now = get().draft;
        if (now && done.version === now.version + 1) set({ draft: { ...now, version: done.version } }, 'mutated');
        return done.value;
      } finally {
        inflight = null;
        release();
      }
    },
    swapConflict: () => {
      const c = get().conflict;
      const d = get().draft;
      if (!c || !d || c.draft !== d.id) return;
      rev += 1;
      set(
        {
          draft: { ...d, ...(c.showing === 'theirs' ? c.mine : c.theirs) },
          conflict: { ...c, showing: c.showing === 'theirs' ? 'mine' : 'theirs' },
          save: 'dirty',
          ...(c.fields.includes('body') ? { bodyEpoch: get().bodyEpoch + 1 } : {}),
        },
        'swapConflict',
      );
      schedule();
      keepSoon();
    },
    restore: (server, local) => {
      if (!local || get().draft?.id !== server.id) return;
      if (DRAFT_FIELDS.every((key) => sameField(local.fields[key], server[key]))) {
        void forget(server.id);
        return;
      }
      // The server's draft moved on since this device kept its copy: merge against the base that copy started from.
      const moved = local.version !== server.version;
      if (moved) base = local.base;
      rev += 1;
      set({ draft: { ...server, ...local.fields, version: local.version }, save: 'dirty', bodyEpoch: get().bodyEpoch + 1 }, 'restored');
      if (moved && merge(server)) {
        rev = 0;
        set({ save: 'saved' }, 'restoredMerged');
        void forget(server.id);
        return;
      }
      schedule();
      keepSoon();
    },
    forget: (id) => {
      dropped = id;
      return forget(id);
    },
    stop,
  };
}
