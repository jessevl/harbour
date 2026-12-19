/**
 * @file WorkEmpty.test.tsx
 * @description The Work view's empty line: it names the connected work calendar and what Work shows, or says none is connected and links to Settings, Work ICS feed.
 */
import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { CalCollection } from '@/api/davTypes';
import { workEmptyWords } from '@/lib/workEmptyWords';
import { WorkEmpty } from './WorkEmpty';

vi.mock('@tanstack/react-router', () => ({ useRouter: () => ({ history: { push: vi.fn() } }) }));

const outlook = { name: 'Outlook (work)', work: true, kind: 'calendar' } as CalCollection;
const family = { name: 'Family', work: false, kind: 'calendar' } as CalCollection;

describe('workEmptyWords', () => {
  it('names the work calendar there is', () => {
    const { text, connect } = workEmptyWords([family, outlook], 'this week');
    expect(text).toBe('Nothing from Outlook (work) this week. Work shows your work calendars and your own meetings and calls, without the family’s things.');
    expect(connect).toBe(false);
    expect(workEmptyWords([outlook, { ...outlook, name: 'Other' }], 'this month').text).toMatch(/^Nothing from your work calendars this month\./);
  });
  it('says none is connected, and points to where one is', () => {
    expect(workEmptyWords([family], 'this week')).toMatchObject({ connect: true, text: expect.stringMatching(/^No work calendar is connected\. Work shows/) as string });
  });
});

describe('WorkEmpty', () => {
  it('is one line with a link to the Work ICS feed settings', () => {
    render(<WorkEmpty collections={[family]} period="this week" />);
    expect(screen.getByTestId('work-empty')).toHaveTextContent('No work calendar is connected.');
    expect(screen.getByRole('link', { name: 'Connect one' })).toHaveAttribute('href', '/settings/work-feed');
  });
});
