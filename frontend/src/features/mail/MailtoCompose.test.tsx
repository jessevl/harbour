/**
 * @file MailtoCompose.test.tsx
 * @description `/mail/compose?to=<mailto URL>`: a new draft is started once and filled with the link's recipients, subject and body (above the signature), then opened on the compose page in place of the link's address; a draft that cannot be started says so with a way to the Inbox; one that cannot be filled still opens.
 */
import type { ReactNode } from 'react';
import { render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Draft } from '@/api/composeTypes';
import { MailtoCompose } from './MailtoCompose';

const api = vi.hoisted(() => ({ createDraft: vi.fn(), saveDraft: vi.fn() }));
vi.mock('@/api/composeApi', () => api);
const navigate = vi.hoisted(() => vi.fn());
vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => navigate,
  Link: ({ children }: { children: ReactNode }) => <a href="/mail/inbox">{children}</a>,
}));

const draft: Draft = { id: 'd9', account: 'a1', thread: '', kind: 'new', to: [], cc: [], bcc: [], subject: '', body: { text: '\n-- \nJelle', html: '<p><br></p><p><br></p><p>-- </p><p>Jelle</p>' }, attachments: [], savedAt: '', providerSavedAt: '', version: 1, writer: 'u1', savedBy: 'u1' };

beforeEach(() => vi.clearAllMocks());

describe('MailtoCompose', () => {
  it('starts one draft with what the link says and opens it in place of the link', async () => {
    api.createDraft.mockResolvedValue(draft);
    api.saveDraft.mockResolvedValue({ status: 'saved', draft });
    render(<MailtoCompose link="mailto:wil@example.org?cc=silke@example.org&subject=Play%20date&body=Saturday%3F" />);
    await waitFor(() => expect(navigate).toHaveBeenCalledWith({ to: '/mail/compose/$draftId', params: { draftId: 'd9' }, replace: true }));
    expect(api.createDraft).toHaveBeenCalledTimes(1);
    expect(api.createDraft).toHaveBeenCalledWith({ kind: 'new' });
    const saved = api.saveDraft.mock.calls[0]?.[1];
    expect(saved).toMatchObject({ account: 'a1', subject: 'Play date', version: 1, to: [{ address: 'wil@example.org' }], cc: [{ address: 'silke@example.org' }] });
    expect(saved.body.html).toBe('<p>Saturday?</p><p><br></p><p>-- </p><p>Jelle</p>');
  });

  it('opens the draft even when it could not be filled', async () => {
    api.createDraft.mockResolvedValue(draft);
    api.saveDraft.mockRejectedValue(new Error('offline'));
    render(<MailtoCompose link="mailto:wil@example.org" />);
    await waitFor(() => expect(navigate).toHaveBeenCalled());
  });

  it('says so when no draft could be started', async () => {
    api.createDraft.mockRejectedValue(new Error('no account'));
    render(<MailtoCompose link="mailto:wil@example.org" />);
    expect(await screen.findByRole('alert')).toHaveTextContent('could not be started');
    expect(screen.getByText('Go to the Inbox')).toBeInTheDocument();
    expect(navigate).not.toHaveBeenCalled();
  });
});
