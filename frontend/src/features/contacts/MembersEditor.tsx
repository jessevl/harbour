/**
 * @file MembersEditor.tsx
 * @description "Who lives there": a row for each member with their name, one role (Parent, Child, Sitter, Teacher or Other, as a radio group), the number and e-mail address the parse found, and Add someone for a partner, another child or a grandparent. Rows can be removed.
 * Used by: the New contact page.
 */
import { LineIcon } from '@frameer/icons/LineIcon';
import { MEMBER_ROLES, type MemberRole } from '@/api/contactsTypes';
import { ROLE_LABELS } from '@/lib/contactsSelect';
import { PersonAvatar } from '@/ui/PersonAvatar';
import type { DraftMember } from './draft';
import { memberKey } from './draft';

const ROLE = 'h-7 rounded-full border px-3 text-[12.5px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export function MembersEditor({ members, onChange }: { members: DraftMember[]; onChange: (members: DraftMember[]) => void }) {
  const set = (key: string, patch: Partial<DraftMember>) => onChange(members.map((m) => (m.key === key ? { ...m, ...patch } : m)));
  return (
    <div className="overflow-clip rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)]">
      <ul aria-label="Who lives there">
        {members.map((m) => {
          const phone = m.card.phones?.[0]?.value;
          const mail = m.card.emails?.[0]?.value;
          return (
            <li key={m.key} className="flex items-start gap-3 border-b border-[var(--line)] px-3.5 py-3">
              <PersonAvatar initial={(m.name.trim().charAt(0) || '?').toUpperCase()} hue={m.role === 'child' ? 'pink' : 'green'} size={30} />
              <div className="min-w-0 flex-1">
                <input
                  aria-label="Member name"
                  value={m.name}
                  onChange={(event) => set(m.key, { name: event.target.value })}
                  placeholder="Name"
                  className="w-full bg-transparent text-sm max-md:text-base font-semibold text-[var(--ink)] outline-none placeholder:text-[var(--ink-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
                />
                <div role="radiogroup" aria-label={`Role of ${m.name || 'this member'}`} className="mt-1.5 flex flex-wrap gap-1.5">
                  {MEMBER_ROLES.map((role: MemberRole) => (
                    <button
                      key={role}
                      type="button"
                      role="radio"
                      aria-checked={m.role === role}
                      onClick={() => set(m.key, { role })}
                      className={`${ROLE} ${m.role === role ? 'border-[var(--line-2)] bg-[var(--paper-3)] text-[var(--ink)]' : 'border-[var(--line)] text-[var(--ink-2)] hover:bg-[var(--hover)]'}`}
                    >
                      {ROLE_LABELS[role]}
                    </button>
                  ))}
                </div>
              </div>
              <div className="flex flex-col items-end text-[12.5px] tabular-nums text-[var(--ink-2)]">
                {phone ? <span>{phone}</span> : null}
                {mail ? <span>{mail}</span> : null}
              </div>
              <button type="button" aria-label={`Remove ${m.name || 'this member'}`} onClick={() => onChange(members.filter((x) => x.key !== m.key))} className="flex h-7 w-7 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
                <LineIcon name="trash" size={16} />
              </button>
            </li>
          );
        })}
      </ul>
      <button
        type="button"
        onClick={() => onChange([...members, { key: memberKey(), name: '', role: 'other', card: {} }])}
        className="flex w-full items-center gap-2.5 px-3.5 py-3 text-left text-[13px] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-[var(--coral-line)]"
      >
        <span className="inline-flex h-7 items-center gap-1.5 rounded-full border border-dashed border-[var(--line-2)] px-3 text-[var(--ink)]">
          <LineIcon name="new" size={14} />
          Add someone
        </span>
        A partner, another child, a grandparent who lives there
      </button>
    </div>
  );
}
