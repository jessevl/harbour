/**
 * @file DriftAddress.tsx
 * @description The Drift address row of Settings › Phones and apps: where your Drift is (`https://drift.example.org`), on the row; it opens to the field with Save and Remove (typed text asks before the page is left; a refused address says why under the field). With one, "Add to Drift" on an event found in a mail copies the task for Drift and opens it; without one the button is not shown. It is yours, not the household's: each adult keeps their own.
 * Used by: Settings › Phones and apps.
 */
import { useEffect, useState } from 'react';
import { Input, toastError, toastSuccess } from '@frameer/components';
import { putDriftUrl } from '@/api/composeApi';
import { getDriftUrl } from '@/api/mailApi';
import { useMailStore } from '@/stores/mailStore';
import { Row } from '@frameer/settings';
import { ROW_BUTTON, SAVE_BUTTON } from '@frameer/settings';
import { useUnsavedText } from '@/ui/unsavedText';
import { useRefusedField } from '@/ui/useRefusedField';

/** What a refused address means (PUT /api/me/drift names `url`). */
const DRIFT_FIELDS = { url: 'Give a full address that starts with https://.' };

export function DriftAddress() {
  const [saved, setSaved] = useState<string | null>(null);
  const [value, setValue] = useState('');
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState(false);
  const refused = useRefusedField(DRIFT_FIELDS);
  useUnsavedText('drift-address', saved !== null && value.trim() !== saved);

  useEffect(() => {
    let live = true;
    getDriftUrl().then(
      (url) => {
        if (!live) return;
        setSaved(url);
        setValue(url);
      },
      () => live && setSaved(''),
    );
    return () => {
      live = false;
    };
  }, []);

  const save = async (next: string) => {
    setBusy(true);
    try {
      await putDriftUrl(next);
      setSaved(next);
      setValue(next);
      setOpen(false);
      useMailStore.setState({ drift: next });
      toastSuccess(next === '' ? 'Drift address removed' : 'Drift address saved');
    } catch (error) {
      const words = refused.fail(error, 'The Drift address was not saved.');
      if (words) toastError(words);
    } finally {
      setBusy(false);
    }
  };

  if (saved === null) return <Row line="listchecks" label="Drift" value="…" />;
  return (
    <Row line="listchecks" label="Drift" hint="Add to Drift on a mail opens it" value={saved === '' ? 'Not set' : saved.replace(/^https?:\/\//, '')} open={open} onOpenChange={setOpen} testId="drift-address">
      <form
        aria-label="Drift address"
        className="space-y-2"
        onSubmit={(event) => {
          event.preventDefault();
          void save(value.trim());
        }}
      >
        <Input {...refused.mark('url')} error={refused.said('url')} label="Drift address" value={value} onChange={(event) => setValue(event.target.value)} placeholder="https://drift.example.org" />
        <div className="flex justify-end gap-2">
          {saved !== '' ? (
            <button type="button" disabled={busy} className={ROW_BUTTON} onClick={() => void save('')}>
              Remove
            </button>
          ) : null}
          <button type="submit" disabled={busy || value.trim() === saved} className={SAVE_BUTTON}>
            Save
          </button>
        </div>
      </form>
    </Row>
  );
}
