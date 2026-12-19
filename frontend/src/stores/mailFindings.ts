/**
 * @file mailFindings.ts
 * @description The mail store's actions on the open thread's findings: accept (an event, an invitation's answer), add the picked events of a calendar file, dismiss, Undo and Add to Drift. Each is one request with the finding marked busy meanwhile; the finding is replaced from the server's answer and the thread and the list are read again, because accepting one finding changes the rollup. Split from mailStore so that file stays about the list and the threads.
 * Used by: the mail store.
 */
import { toastError } from '@frameer/components';
import { acceptFinding, acceptIcsFinding, dismissFinding, driftFinding, undoFinding } from '@/api/mailApi';
import type { DriftCopy, Finding, ThreadDetail } from '@/api/mailTypes';
import { responseStatus } from '@/api/calendarApi';

interface FindingsState {
  detail: ThreadDetail | null;
  busy: string[];
}

type Set = (change: Partial<FindingsState> | ((s: FindingsState) => Partial<FindingsState>), replace: false, label: string) => void;

export interface FindingActions {
  accept: (finding: string, response?: 'accepted' | 'tentative' | 'declined') => Promise<void>;
  acceptIcs: (finding: string, picks: readonly string[], calendar: string) => Promise<void>;
  dismiss: (finding: string) => Promise<void>;
  undoFinding: (finding: string) => Promise<void>;
  copyForDrift: (finding: string) => Promise<DriftCopy | null>;
}

/** The actions, bound to the store's `set` and to how it reads the open thread (`reloadOpen`) and the list (`refresh`) again. */
export function findingActions(set: Set, reloadOpen: () => Promise<void>, refresh: () => Promise<void>): FindingActions {
  const replace = (finding: Finding) => {
    set((s) => (s.detail ? { detail: { ...s.detail, findings: s.detail.findings.map((f) => (f.id === finding.id ? finding : f)) } } : {}), false, 'finding');
  };

  const withBusy = async (finding: string, work: () => Promise<void>) => {
    set((s) => ({ busy: [...s.busy, finding] }), false, 'busy');
    try {
      await work();
    } finally {
      set((s) => ({ busy: s.busy.filter((id) => id !== finding) }), false, 'idle');
    }
  };

  const after = async () => {
    await Promise.all([reloadOpen(), refresh()]);
  };

  return {
    accept: (finding, response) =>
      withBusy(finding, async () => {
        try {
          replace(await (response ? acceptFinding(finding, undefined, response) : acceptFinding(finding)));
        } catch (error) {
          toastError(responseStatus(error) === 403 ? 'You can’t change that calendar.' : 'That could not be added. Nothing was changed.');
        }
        await after();
      }),

    acceptIcs: (finding, picks, calendar) =>
      withBusy(finding, async () => {
        try {
          replace(await acceptIcsFinding(finding, picks, calendar));
        } catch (error) {
          toastError(responseStatus(error) === 403 ? 'You can’t change that calendar.' : 'Those could not be added. Nothing was changed.');
        }
        await after();
      }),

    dismiss: (finding) =>
      withBusy(finding, async () => {
        try {
          await dismissFinding(finding);
        } catch {
          toastError('That could not be dismissed.');
        }
        await after();
      }),

    undoFinding: (finding) =>
      withBusy(finding, async () => {
        try {
          replace(await undoFinding(finding));
        } catch (error) {
          toastError(responseStatus(error) === 409 ? 'That changed since, so it can’t be undone here.' : 'That could not be undone.');
        }
        await after();
      }),

    copyForDrift: async (finding) => {
      let copy: DriftCopy | null = null;
      await withBusy(finding, async () => {
        try {
          copy = await driftFinding(finding);
        } catch {
          toastError('That could not be prepared for Drift.');
        }
        await reloadOpen();
      });
      return copy;
    },
  };
}
