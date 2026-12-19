/**
 * @file WhoSees.tsx
 * @description "Who sees your events": for one of your calendars, a row of the settings kit for each viewer (You with all details, each other adult, Kids, the family home page and sitter links) with the level they see on the right (Hidden, Busy, Busy + place, Titles, Everything, up to what they may see); the row opens the levels in place. "Leave out free, tentative and private events" is a switch, and under the rows the day as each of them sees it, drawn from the server's preview so the redaction is the server's own. A change is saved at once and the preview follows.
 * Used by: SharingSettings (Settings › Who sees what).
 */
import { useCallback, useEffect, useState } from 'react';
import { ChromeIcon } from '@frameer/components/ui/ChromeIcons';
import { toastError } from '@frameer/components';
import type { Level } from '@/api/davTypes';
import type { CollectionVisibility, PreviewColumn, PreviewInstance, Viewer } from '@/api/devicesTypes';
import { getPreview, getVisibility, putVisibility } from '@/api/visibilityApi';
import { addDays } from '@/lib/calendarDates';
import { requestErrorMessage } from '@/stores/authStore';
import { Group, Note, Row, Switch } from '@frameer/settings';

const LEVELS: Level[] = ['hidden', 'busy', 'busy-place', 'titles', 'everything'];
const LEVEL_LABELS: Record<Level, string> = { hidden: 'Hidden', busy: 'Busy', 'busy-place': 'Busy + place', titles: 'Titles', everything: 'Everything' };
/** What the two viewers that are not people are, in a line under their name. */
const WEB_HINTS: Record<string, string> = { 'family-page': 'The family home page', sitter: 'Only calendars a sitter link chooses' };
const WHEN = new Intl.DateTimeFormat('en-GB', { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'UTC' });

function ViewerRow({ viewer, onPick }: { viewer: Viewer; onPick: (level: Level) => void }) {
  const options = LEVELS.slice(0, LEVELS.indexOf(viewer.cap) + 1);
  const line = viewer.viewer === 'family-page' ? 'home' : viewer.viewer === 'sitter' ? 'copylink' : viewer.viewer.startsWith('role:') ? 'people' : 'user';
  if (!viewer.available) return <Row line={line} label={viewer.label} hint={WEB_HINTS[viewer.viewer]} value="Comes later" testId={`viewer-${viewer.viewer}`} />;
  return (
    <Row line={line} label={viewer.label} hint={WEB_HINTS[viewer.viewer]} value={LEVEL_LABELS[viewer.level]} testId={`viewer-${viewer.viewer}`}>
      <span role="radiogroup" aria-label={`What ${viewer.label} sees`} className="inline-flex flex-wrap gap-0.5 rounded-xl bg-[var(--paper-3)] p-[3px]">
        {options.map((level) => (
          <button
            key={level}
            type="button"
            role="radio"
            aria-checked={viewer.level === level}
            onClick={() => viewer.level !== level && onPick(level)}
            className={`h-8 rounded-[9px] px-2.5 max-md:h-11 text-[12.5px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${viewer.level === level ? 'bg-[var(--paper)] text-[var(--ink)] shadow-[var(--shadow-pill)]' : 'text-[var(--ink-2)] hover:text-[var(--ink)]'}`}
          >
            {LEVEL_LABELS[level]}
          </button>
        ))}
      </span>
    </Row>
  );
}

function Tile({ instance }: { instance: PreviewInstance }) {
  const redacted = instance.level === 'busy' || instance.level === 'busy-place';
  const place = instance.location ? ` · ${instance.location}` : '';
  return (
    <li
      data-level={instance.level}
      className={`rounded-[10px] px-2.5 py-1.5 text-xs leading-[1.35] ${redacted ? 'bg-[var(--paper-3)] text-[var(--ink-2)]' : 'bg-[var(--hue-blue-fill)] text-[var(--hue-blue-ink)]'}`}
    >
      <b className={`block font-semibold ${redacted ? 'text-[var(--ink)]' : ''}`}>{instance.summary}</b>
      {instance.start.slice(11, 16)}
      {place}
    </li>
  );
}

function Preview({ columns, date, onShift }: { columns: PreviewColumn[]; date: string; onShift: (n: number) => void }) {
  const nav = 'flex h-7 w-7 max-md:h-11 max-md:w-11 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
  return (
    <section aria-label="Your day as each sees it" className="flex flex-col gap-2">
      <div className="flex items-center justify-between">
        <h3 className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">{WHEN.format(new Date(`${date}T00:00:00Z`))}, as each sees it</h3>
        <span className="flex">
          <button type="button" aria-label="Previous day" onClick={() => onShift(-1)} className={nav}><ChromeIcon name="chevronLeft" className="h-3.5 w-3.5" /></button>
          <button type="button" aria-label="Next day" onClick={() => onShift(1)} className={`${nav} rotate-180`}><ChromeIcon name="chevronLeft" className="h-3.5 w-3.5" /></button>
        </span>
      </div>
      <div className="grid gap-2" style={{ gridTemplateColumns: `repeat(${Math.max(columns.length, 1)}, minmax(0, 1fr))` }} data-testid="preview">
        {columns.map((column) => (
          <div key={column.viewer} className="flex flex-col gap-1.5" data-testid={`preview-${column.viewer}`}>
            <span className="text-xs text-[var(--ink-2)]">{column.label}</span>
            <ul aria-label={`${column.label} sees`} className="flex flex-col gap-1.5">
              {column.instances.length === 0 ? <li className="text-xs text-[var(--ink-3)]">Nothing</li> : column.instances.map((i) => <Tile key={`${i.objectId}${i.start}`} instance={i} />)}
            </ul>
          </div>
        ))}
      </div>
    </section>
  );
}

export function WhoSees({ collection, me, today }: { collection: string; me: string; today: string }) {
  const [vis, setVis] = useState<CollectionVisibility | null>(null);
  const [columns, setColumns] = useState<PreviewColumn[]>([]);
  const [date, setDate] = useState(today);

  useEffect(() => {
    let live = true;
    void getVisibility(collection).then((v) => live && setVis(v)).catch((e) => toastError(requestErrorMessage(e, 'Could not load who sees this calendar')));
    return () => {
      live = false;
    };
  }, [collection]);

  const keys = vis ? [`user:${me}`, ...vis.viewers.filter((v) => v.available).map((v) => v.viewer)].join(',') : '';
  const levels = vis ? vis.viewers.map((v) => v.level).join(',') + String(vis.leaveOut) : '';
  const refreshPreview = useCallback(() => getPreview(collection, date, keys.split(',')), [collection, date, keys]);
  useEffect(() => {
    if (keys === '') return;
    let live = true;
    void refreshPreview().then((p) => live && setColumns(p.columns.map((c) => (c.viewer === `user:${me}` ? { ...c, label: 'You' } : c)))).catch(() => undefined);
    return () => {
      live = false;
    };
  }, [refreshPreview, keys, levels, me]);

  const save = async (change: Parameters<typeof putVisibility>[1]) => {
    try {
      setVis(await putVisibility(collection, change));
    } catch (error) {
      toastError(requestErrorMessage(error, 'Could not save that'));
    }
  };

  if (!vis) return <Note role="status">Loading…</Note>;
  return (
    <div className="flex flex-col gap-5" data-testid="who-sees">
      <Group label="Who sees your events">
        <Row line="user" label="You" value="All details" />
        {vis.viewers.map((viewer) => (
          <ViewerRow key={viewer.viewer} viewer={viewer} onPick={(level) => void save({ rules: [{ viewer: viewer.viewer, level }] })} />
        ))}
        <Row line="hidden" label="Leave out free, tentative and private events" control={<Switch on={vis.leaveOut} label="Leave out events marked free, tentative or private" onChange={(on) => void save({ leaveOut: on, rules: [] })} />} />
      </Group>
      <Preview columns={columns.map((c) => ({ ...c, label: vis.viewers.find((v) => v.viewer === c.viewer)?.label ?? c.label }))} date={date} onShift={(n) => setDate((d) => addDays(d, n))} />
    </div>
  );
}
