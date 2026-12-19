/**
 * @file WaitingPage.test.tsx
 * @description Waiting for reply lists the reminders with when Harbour looks and Cancel, says when nothing waits, and offers Try again when the list could not be read.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Reminder } from '@/api/mailTypes';
import { useMailReminders } from '@/stores/mailRemindersStore';
import { WaitingPage } from './WaitingPage';

const cancel = vi.fn(() => Promise.resolve());
const load = vi.fn(() => Promise.resolve());
vi.mock('@frameer/shell/AppLink', () => ({ AppLink: (p: { href: string; children: React.ReactNode }) => <a href={p.href}>{p.children}</a> }));
vi.mock('@frameer/shell/parts', () => ({ STAGE_SCROLL: '', stageScroll: {}, StageCrumb: () => null }));
vi.mock('./MailStatusLine', () => ({ MailStatusLine: () => null }));
vi.mock('@/ui/QuietEmpty', () => ({ QuietEmpty: (p: { title: string }) => <p>{p.title}</p> }));

const one = { id: 'r1', due: '2026-11-20T07:30:00+01:00', thread: { id: 't1', who: 'Wil', subject: 'Plans' } } as Reminder;

beforeEach(() => {
  cancel.mockClear();
  load.mockClear();
  useMailReminders.setState({ reminders: [one], loaded: true, failed: false, load, cancel });
});

describe('WaitingPage', () => {
  it('lists a reminder and cancels it', () => {
    render(<WaitingPage />);
    expect(screen.getByTestId('waiting-row')).toHaveTextContent('Plans');
    expect(screen.getByRole('link')).toHaveAttribute('href', '/mail/sent/t1');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel the reminder for Plans' }));
    expect(cancel).toHaveBeenCalledWith('t1');
  });
  it('says when nothing waits', () => {
    useMailReminders.setState({ reminders: [] });
    render(<WaitingPage />);
    expect(screen.getByText('Nothing is waiting for a reply')).toBeInTheDocument();
  });
  it('offers Try again when the list failed', () => {
    useMailReminders.setState({ reminders: [], failed: true });
    render(<WaitingPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(load).toHaveBeenCalledTimes(2);
  });
});
