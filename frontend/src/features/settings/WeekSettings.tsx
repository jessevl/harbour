/**
 * @file WeekSettings.tsx
 * @description Settings › Week and holidays: the household's calendar rhythm as four rows that save as soon as they change, through `PATCH /api/family/settings`: the first day of the week (Monday or Sunday on the row; every screen that draws weeks follows it for everyone in the household), the public holidays (the country on the row, the list on a tap), the school terms (the term calendar on the row: events marked "term only" skip its holiday weeks; besides the household's calendars it offers the Dutch school holidays Harbour ships, per region) and dinner time (a time on the row; dinner is on the calendar every day). There is no typed text, so no Save. A choice the server refuses says why under its row and the row shows the saved value again. For adults only; anyone else gets one line, and a failed load says so with Try again.
 * Used by: the settings page.
 */
import { useCallback, useEffect, useState } from 'react';
import { Segmented, Select, toastError } from '@frameer/components';
import { TimeField } from '@frameer/components/ui/date';
import { getFamilySettings, patchFamilySettings } from '@/api/familyApi';
import type { FamilySettings, FamilySettingsPatch } from '@/api/familyTypes';
import { useMePerson } from '@/stores/mePerson';
import { RefusedNote } from '@/ui/RefusedNote';
import { Group, Note, Row } from '@frameer/settings';
import { useRefusedField } from '@/ui/useRefusedField';

/** What a refused setting means (PATCH /api/family/settings names it). */
const SETTINGS_FIELDS = {
  termCalendar: 'Choose another calendar: that one is gone or not yours to use.',
  dinnerTime: 'Choose a time such as 18:00.',
  country: 'Choose one of the countries listed, or None.',
};

/** "25 August 2030". */
function untilWords(date: string): string {
  return new Date(`${date}T00:00:00Z`).toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
}

const WEEK_STARTS = [
  { id: 'monday', label: 'Mon' },
  { id: 'sunday', label: 'Sun' },
] as const;

function Rows({ settings, onSaved }: { settings: FamilySettings; onSaved: (next: FamilySettings) => void }) {
  const refused = useRefusedField(SETTINGS_FIELDS, { focus: false });
  const [saving, setSaving] = useState(false);
  const save = (patch: FamilySettingsPatch) => {
    setSaving(true);
    refused.clear();
    patchFamilySettings(patch)
      .then(onSaved, (error: unknown) => {
        const words = refused.fail(error, 'Could not save that');
        if (words) toastError(words);
      })
      .finally(() => setSaving(false));
  };
  const term = settings.calendars.find((c) => c.id === settings.termCalendar);
  const country = settings.countries?.find((c) => c.code === settings.country);

  return (
    <Group label="Week and holidays">
      <Row
        line="calendarrange"
        label="Week starts on"
        control={<Segmented label="First day of the week" options={WEEK_STARTS} value={settings.weekStart === 'sunday' ? 'sunday' : 'monday'} disabled={saving} onChange={(weekStart) => save({ weekStart })} className="max-sm:h-[50px] max-sm:[&>[role=radio]]:min-w-11" />}
      />
      {settings.countries ? (
        <Row line="flag" label="Public holidays" value={country?.name ?? 'None'}>
          <Select value={settings.country ?? ''} onChange={(next) => next !== (settings.country ?? '') && save({ country: next })} aria-label="Country" fullWidth options={[{ value: '', label: 'None' }, ...settings.countries.map((c) => ({ value: c.code, label: c.name }))]} />
          <RefusedNote text={refused.said('country')} live />
        </Row>
      ) : null}
      <Row line="book" label="School terms" hint="Term-only events skip the holidays" value={term?.name ?? 'None'}>
        <Select value={settings.termCalendar} onChange={(next) => next !== settings.termCalendar && save({ termCalendar: next })} aria-label="Term calendar" fullWidth options={[{ value: '', label: 'None' }, ...settings.calendars.map((c) => ({ value: c.id, label: c.name }))]} />
        {term?.builtin ? (
          <p className="text-[12.5px] text-[var(--ink-2)]" data-testid="builtin-term-note">
            The government&rsquo;s dates{term.until ? `, up to ${untilWords(term.until)}` : ''}. Autumn and spring are advised: if your school differs, use its calendar.
          </p>
        ) : null}
        <RefusedNote text={refused.said('termCalendar')} live />
      </Row>
      <Row
        line="timer"
        label="Dinner"
        hint={refused.said('dinnerTime') ?? 'On the calendar every day'}
        control={<TimeField label="Dinner time" value={settings.dinnerTime || null} onChange={(time) => time && time !== settings.dinnerTime && save({ dinnerTime: time })} className="w-[104px]" labelClassName="sr-only" />}
      />
    </Group>
  );
}

export function WeekSettings() {
  const me = useMePerson();
  const adult = me?.role === 'adult';
  const [settings, setSettings] = useState<FamilySettings | null>(null);
  const [failed, setFailed] = useState(false);
  const load = useCallback(() => getFamilySettings().then(setSettings, () => setFailed(true)), []);
  useEffect(() => {
    if (adult) void load();
  }, [adult, load]);

  if (me && !adult) return <Note>For the household&rsquo;s adults.</Note>;
  if (failed) {
    return (
      <Note role="alert">
        Could not load these settings.{' '}
        <button
          type="button"
          className="underline underline-offset-2"
          onClick={() => {
            setFailed(false);
            void load();
          }}
        >
          Try again
        </button>
      </Note>
    );
  }
  if (!settings) return <Note role="status">Loading…</Note>;
  return (
    <div className="space-y-6" data-testid="family-space-settings">
      <Rows settings={settings} onSaved={setSettings} />
    </div>
  );
}
