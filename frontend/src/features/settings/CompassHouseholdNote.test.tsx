/**
 * @file CompassHouseholdNote.test.tsx
 * @description The line every adult reads under Mail accounts: it names the features the household's switches leave on, and says nothing when Compass is not set up, every feature is off, or the status cannot be read.
 */
import { render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CompassStatus } from '@/api/compassApi';
import { householdWords } from '@/lib/compassWords';
import { CompassHouseholdNote } from './CompassHouseholdNote';

const api = vi.hoisted(() => ({ getCompass: vi.fn() }));
vi.mock('@/api/compassApi', async (importOriginal) => ({ ...(await importOriginal<object>()), ...api }));

const on = { gist: true, lines: true, replies: true, recipe: true };
const off = { gist: false, lines: false, replies: false, recipe: false };
const status = (over: Partial<CompassStatus> = {}): CompassStatus => ({ configured: true, managed: true, ready: true, loading: false, model: '', device: '', can: off, url: '', tokenSet: false, switches: on, ...over });

beforeEach(() => vi.clearAllMocks());

describe('householdWords', () => {
  it('names the features that run, whether or not Compass answers now', () => {
    expect(householdWords(status({ ready: false, switches: { ...off, gist: true, replies: true } }))).toBe(
      'Compass, the household’s own AI, reads mail here on your server for a gist of long threads and quick replies. Nothing goes to a cloud service. The admins choose this for the whole household.',
    );
    expect(householdWords(status())).toContain('for a gist of long threads, a line per mail under Updates, quick replies and recipes to add to meals.');
  });
  it('says nothing without Compass or with every feature off', () => {
    expect(householdWords(status({ configured: false }))).toBeNull();
    expect(householdWords(status({ switches: off }))).toBeNull();
  });
});

describe('CompassHouseholdNote', () => {
  it('shows the line when Compass is on', async () => {
    api.getCompass.mockResolvedValue(status({ switches: { ...off, replies: true } }));
    render(<CompassHouseholdNote />);
    expect(await screen.findByTestId('compass-household')).toHaveTextContent('for quick replies.');
  });
  it('stays away when the status cannot be read', async () => {
    api.getCompass.mockRejectedValue(new Error('offline'));
    render(<CompassHouseholdNote />);
    await waitFor(() => expect(api.getCompass).toHaveBeenCalled());
    expect(screen.queryByTestId('compass-household')).toBeNull();
  });
});
