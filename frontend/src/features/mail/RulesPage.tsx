/**
 * @file RulesPage.tsx
 * @description Rules (`/mail/rules`): the person's rules and the Home mailbox's, each list in its order, with the built-in one ("Automated and bulk mail → Updates") among them. Each rule says what it matches and does, and has a switch, Move up and Move down, a choice of Updates or Inbox for a rule that sorts mail (there is one Inbox; an older rule that said Family says Inbox), and Delete for a rule that is not built in. A rule Block sender made ("From zoe@example.org → Spam") is marked Blocked and its Delete says Unblock. The order decides what goes under Updates: the first rule that matches sorts the mail. Rules are made from a thread's Move menu with "Always for this sender"; writing one by hand is not in this version.
 * Used by: the `/mail/rules` route, as a lazy chunk.
 */
import { useEffect, useState } from 'react';
import { Select } from '@frameer/components';
import { deleteRule, listRules, orderRules, patchRule } from '@/api/mailApi';
import { CHIPS, type ChipFilter, type MailRule } from '@/api/mailTypes';
import { describeRule, moveRule, splitRules } from '@/lib/mailRules';
import { isBlockRule } from '@/lib/mailBlock';
import { chipLabel } from '@/lib/mailSelect';
import { STAGE_SCROLL, StageCrumb, stageScroll } from '@frameer/shell/parts';
import { QuietEmpty } from '@/ui/QuietEmpty';

const BUTTON = 'h-8 max-md:h-11 max-md:min-w-11 rounded-full border border-[var(--line-2)] px-3 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';

interface RuleActions {
  toggle: (rule: MailRule) => void;
  setChip: (rule: MailRule, chip: ChipFilter) => void;
  move: (list: MailRule[], rule: MailRule, step: 1 | -1) => void;
  remove: (rule: MailRule) => void;
}

function RuleRow({ rule, list, at, act }: { rule: MailRule; list: MailRule[]; at: number; act: RuleActions }) {
  const name = rule.name || 'Rule';
  const block = isBlockRule(rule);
  return (
    <li data-testid="rule" data-builtin={rule.builtin || undefined} className="flex flex-wrap items-center gap-2 border-b border-[var(--line)] px-3.5 py-3 last:border-b-0">
      <div className="min-w-0 flex-1 max-sm:basis-full">
        <p className="flex items-center gap-2 truncate text-sm font-medium text-[var(--ink)]">
          {name}
          {rule.builtin ? <span className="rounded-full bg-[var(--paper-3)] px-2 text-[11px] font-semibold text-[var(--ink-2)]">Built-in</span> : null}
          {block ? <span className="rounded-full bg-[var(--paper-3)] px-2 text-[11px] font-semibold text-[var(--ink-2)]">Blocked</span> : null}
        </p>
        <p className="truncate text-[12.5px] text-[var(--ink-2)]">{describeRule(rule)}</p>
      </div>
      {rule.action.chip ? (
        <Select aria-label={`What ${name} does`} size="sm" value={rule.action.chip} onChange={(value) => act.setChip(rule, CHIPS.find((c) => c === value) ?? 'inbox')} options={CHIPS.map((chip) => ({ value: chip, label: chipLabel(chip) }))} />
      ) : null}
      <label className="flex items-center gap-1.5 text-[13px] text-[var(--ink)] max-md:min-h-11 max-md:px-1">
        <input type="checkbox" checked={rule.enabled} onChange={() => act.toggle(rule)} aria-label={`${name} is on`} />
        On
      </label>
      <button type="button" disabled={at === 0} onClick={() => act.move(list, rule, -1)} aria-label={`Move ${name} up`} className={BUTTON}>
        Up
      </button>
      <button type="button" disabled={at === list.length - 1} onClick={() => act.move(list, rule, 1)} aria-label={`Move ${name} down`} className={BUTTON}>
        Down
      </button>
      {rule.builtin ? null : (
        <button type="button" onClick={() => act.remove(rule)} aria-label={block ? `Unblock ${rule.match.from[0] ?? ''}` : `Delete ${name}`} className={BUTTON}>
          {block ? 'Unblock' : 'Delete'}
        </button>
      )}
    </li>
  );
}

function RuleList({ title, list, act }: { title: string; list: MailRule[]; act: RuleActions }) {
  if (list.length === 0) return null;
  return (
    <section aria-label={title} className="flex flex-col gap-2">
      <h2 className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">{title}</h2>
      <ol className="rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)]">
        {list.map((rule, at) => (
          <RuleRow key={rule.id} rule={rule} list={list} at={at} act={act} />
        ))}
      </ol>
    </section>
  );
}

export function RulesPage() {
  const [rules, setRules] = useState<MailRule[] | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    listRules().then(setRules, () => setFailed(true));
  }, []);

  const replace = (saved: MailRule) => setRules((all) => all?.map((r) => (r.id === saved.id ? saved : r)) ?? null);
  const attempt = async (work: () => Promise<void>) => {
    try {
      await work();
      setFailed(false);
    } catch {
      setFailed(true);
    }
  };
  const act: RuleActions = {
    toggle: (rule) => void attempt(async () => replace(await patchRule(rule.id, { enabled: !rule.enabled }))),
    setChip: (rule, chip) => void attempt(async () => replace(await patchRule(rule.id, { action: { ...rule.action, chip } }))),
    move: (list, rule, step) => {
      const ids = moveRule(list, rule.id, step);
      if (ids) void attempt(async () => setRules(await orderRules(ids)));
    },
    remove: (rule) =>
      void attempt(async () => {
        await deleteRule(rule.id);
        setRules((all) => all?.filter((r) => r.id !== rule.id) ?? null);
      }),
  };
  const { mine, home } = splitRules(rules ?? []);

  return (
    <section aria-label="Rules" {...stageScroll} className={`h-full overflow-y-auto ${STAGE_SCROLL}`}>
      <StageCrumb label="Rules" />
      <div className="mx-auto flex max-w-[720px] flex-col gap-4 px-8 pb-24 pt-7 max-sm:px-4">
        <h1 className="max-md:sr-only text-2xl font-[650] tracking-[-0.015em] text-[var(--ink)]">Rules</h1>
        <p className="text-[13.5px] text-[var(--ink-2)]">These rules put mail under Updates or keep it in the Inbox, file it into a folder or into Spam, as it arrives. The first rule that matches decides, so the order matters. Move a thread with “Always for this sender” to make one; “Block” in a thread’s menu makes one that sends a sender to Spam, and Unblock deletes it.</p>
        {failed ? (
          <p role="status" className="text-sm text-[var(--ink-2)]">
            The rules could not be loaded or saved. Try again in a moment.
          </p>
        ) : null}
        {rules === null && !failed ? (
          <p role="status" className="text-sm text-[var(--ink-2)]">
            Loading the rules…
          </p>
        ) : null}
        {rules?.length === 0 ? (
          <QuietEmpty section="mail" size="full" title="No rules yet">
            Rules put mail under Updates, or into a folder, as it arrives.
          </QuietEmpty>
        ) : null}
        <RuleList title="Your rules" list={mine} act={act} />
        <RuleList title="Home mailbox" list={home} act={act} />
      </div>
    </section>
  );
}
