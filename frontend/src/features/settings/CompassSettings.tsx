/**
 * @file CompassSettings.tsx
 * @description Settings › Compass, for the household's admins: whether the suite's AI service answers (and which model, on the CPU or the GPU) with Test; the address and token only when Yard did not give them; and a switch per AI feature (the thread gist, what's in a mail, quick replies, recipes to meals; events are the rules' alone). A switch saves as it is flipped; switched off, what Compass wrote for it stops showing. Without Compass Harbour works as before, so the page says "Not set up" and nothing more.
 * Used by: the settings page.
 */
import { useEffect, useState } from 'react';
import { Input, toastError } from '@frameer/components';
import type { LineName } from '@frameer/icons/LineIcon';
import { COMPASS_FEATURES, getCompass, patchCompass, testCompass, type CompassFeature, type CompassStatus, type CompassTest } from '@/api/compassApi';
import { COMPASS_LABELS, compassValue, testWords } from '@/lib/compassWords';
import { Group, Note, Row, Switch } from '@frameer/settings';
import { ROW_BUTTON, SAVE_BUTTON } from '@frameer/settings';
import { useUnsavedText } from '@/ui/unsavedText';

const FEATURES: Record<CompassFeature, { label: string; hint: string; line: LineName }> = {
  gist: { label: COMPASS_LABELS.gist, hint: 'Above four mails or more', line: 'comment' },
  lines: { label: COMPASS_LABELS.lines, hint: 'One line, for Updates and longer mail', line: 'inbox' },
  replies: { label: COMPASS_LABELS.replies, hint: 'For mail that asks you something', line: 'send' },
  recipe: { label: COMPASS_LABELS.recipe, hint: 'Add to meals on a recipe', line: 'note' },
};

function Connection({ status, onSaved }: { status: CompassStatus; onSaved: (s: CompassStatus) => void }) {
  const [url, setUrl] = useState(status.url);
  const [token, setToken] = useState('');
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState(false);
  useUnsavedText('compass-connection', url.trim() !== status.url || token.trim() !== '');
  const save = async () => {
    setBusy(true);
    try {
      const patch: { url: string; token?: string } = { url: url.trim() };
      if (token.trim() !== '') patch.token = token.trim();
      onSaved(await patchCompass(patch));
      setToken('');
      setOpen(false);
    } catch {
      toastError('The address was not saved. Compass must be on your own network: a private address or a name such as compass.lan.');
    } finally {
      setBusy(false);
    }
  };
  return (
    <Row line="server" label="Address" value={status.url ? status.url.replace(/^https?:\/\//, '') : 'Not set'} open={open} onOpenChange={setOpen} testId="compass-address">
      <form
        aria-label="Compass address"
        className="space-y-2"
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <Input label="Address" value={url} onChange={(event) => setUrl(event.target.value)} placeholder="http://compass:8040" />
        <Input label="Token" type="password" autoComplete="off" value={token} onChange={(event) => setToken(event.target.value)} placeholder={status.tokenSet ? 'Kept' : 'From compass token add harbour'} />
        <div className="flex justify-end">
          <button type="submit" disabled={busy || (url.trim() === status.url && token.trim() === '')} className={SAVE_BUTTON}>
            Save
          </button>
        </div>
      </form>
    </Row>
  );
}

export function CompassSettings() {
  const [status, setStatus] = useState<CompassStatus | null>(null);
  const [test, setTest] = useState<CompassTest | null>(null);
  const [testing, setTesting] = useState(false);
  useEffect(() => {
    let live = true;
    getCompass().then(
      (s) => live && setStatus(s),
      () => live && toastError('Compass’s settings could not be read.'),
    );
    return () => {
      live = false;
    };
  }, []);

  const runTest = async () => {
    setTesting(true);
    try {
      setTest(await testCompass());
      setStatus(await getCompass());
    } catch {
      setTest({ ok: false, message: 'No answer from the server', version: '', device: '', model: '', loading: false, missing: [] });
    } finally {
      setTesting(false);
    }
  };
  const flip = async (feature: CompassFeature, on: boolean) => {
    if (!status) return;
    setStatus({ ...status, switches: { ...status.switches, [feature]: on } });
    try {
      setStatus(await patchCompass({ switches: { [feature]: on } }));
    } catch {
      setStatus(status);
      toastError('The switch was not saved.');
    }
  };

  if (!status) return <Group><Row line="sparkle" label="Compass" value="…" /></Group>;
  return (
    <div className="space-y-6" data-testid="compass-settings">
      <Group foot={test ? <Note role={test.ok ? 'status' : 'alert'} testId="compass-test-result">{testWords(test)}</Note> : undefined}>
        <Row
          line="sparkle"
          label="Compass"
          hint={status.managed ? 'Set up by Yard' : 'The AI on your server'}
          value={compassValue(status)}
          control={
            status.configured ? (
              <button type="button" className={ROW_BUTTON} disabled={testing} onClick={() => void runTest()} data-testid="compass-test">
                {testing ? 'Testing…' : 'Test'}
              </button>
            ) : undefined
          }
          testId="compass-status"
        />
        {status.managed ? null : <Connection status={status} onSaved={setStatus} />}
      </Group>
      {status.configured ? (
        <Group title="Features">
          {COMPASS_FEATURES.map((f) => (
            <Row key={f} line={FEATURES[f].line} label={FEATURES[f].label} hint={FEATURES[f].hint} control={<Switch on={status.switches[f]} label={FEATURES[f].label} onChange={(on) => void flip(f, on)} />} testId={`compass-${f}`} />
          ))}
        </Group>
      ) : null}
    </div>
  );
}
