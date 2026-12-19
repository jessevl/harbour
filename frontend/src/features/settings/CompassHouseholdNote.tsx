/**
 * @file CompassHouseholdNote.tsx
 * @description The calm line under Settings › Mail accounts that tells every adult Compass is on for the household and which of its features run on their mail. The switches are the household's, set by the admins; there is no per-person opt-out. Nothing shows when Compass is not set up, every feature is off, or the status cannot be read.
 * Used by: features/settings/MailAccountsSettings.
 */
import { useEffect, useState } from 'react';
import { getCompass } from '@/api/compassApi';
import { householdWords } from '@/lib/compassWords';
import { Note } from '@frameer/settings';

export function CompassHouseholdNote() {
  const [words, setWords] = useState<string | null>(null);
  useEffect(() => {
    let live = true;
    getCompass().then(
      (s) => live && setWords(householdWords(s)),
      () => undefined, // a calm line: without the status there is nothing to say
    );
    return () => {
      live = false;
    };
  }, []);
  if (!words) return null;
  return <Note testId="compass-household">{words}</Note>;
}
