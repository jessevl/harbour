/**
 * @file SavedRepliesPage.test.tsx
 * @description Saved replies (`/mail/replies`): the person's own and the Home mailbox's in two lists; a new reply needs a name and its text; Edit changes the name and sharing and keeps the rich text; Delete asks first; what the server refuses is said under the form in the form's words.
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ClientResponseError } from 'pocketbase';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { useSavedReplyStore } from '@/stores/savedReplyStore';
import { SavedRepliesPage } from './SavedRepliesPage';

const api = vi.hoisted(() => ({ listSavedReplies: vi.fn(), createSavedReply: vi.fn(), updateSavedReply: vi.fn(), deleteSavedReply: vi.fn() }));
vi.mock('@/api/mailSavedApi', () => api);
vi.mock('@frameer/shell/parts', async (original) => ({ ...(await original<object>()), StageCrumb: () => null }));
vi.mock('@/ui/QuietEmpty', () => ({ QuietEmpty: ({ title }: { title: string }) => <p>{title}</p> }));

const thanks = { id: 'm1', name: 'Thanks', shared: false, body: { html: '<p><strong>Thanks!</strong></p>', text: 'Thanks!' }, updated: '' };
const address = { id: 's1', name: 'Our address', shared: true, body: { html: '<p>Dorpsstraat 1</p>', text: 'Dorpsstraat 1' }, updated: '' };

beforeEach(() => {
  vi.clearAllMocks();
  useSavedReplyStore.setState({ replies: [], loaded: false, failed: false });
  api.listSavedReplies.mockResolvedValue([address, thanks]);
});

describe('SavedRepliesPage', () => {
  it('lists the person’s own and the shared ones apart', async () => {
    render(<SavedRepliesPage />);
    const yours = await screen.findByRole('region', { name: 'Yours' });
    expect(within(yours).getByText('Thanks')).toBeInTheDocument();
    expect(within(screen.getByRole('region', { name: 'Home mailbox' })).getByText('Our address')).toBeInTheDocument();
  });

  it('asks for a name and the text of a new reply', async () => {
    render(<SavedRepliesPage />);
    await screen.findByRole('region', { name: 'Yours' });
    fireEvent.click(screen.getByRole('button', { name: 'New saved reply' }));
    const form = screen.getByRole('form', { name: 'New saved reply' });
    fireEvent.click(within(form).getByRole('button', { name: 'Add' }));
    expect(within(form).getByRole('alert')).toHaveTextContent('Give the reply a name.');
    fireEvent.change(within(form).getByLabelText('Name'), { target: { value: 'Running late' } });
    fireEvent.click(within(form).getByRole('button', { name: 'Add' }));
    expect(within(form).getByRole('alert')).toHaveTextContent('Write the reply first.');
    expect(api.createSavedReply).not.toHaveBeenCalled();
  });

  it('changes the name and sharing of a reply and keeps its text, and says what the server refused', async () => {
    api.updateSavedReply.mockRejectedValueOnce(new ClientResponseError({ status: 400, response: { message: 'A name has 1 to 100 letters.', data: { fields: { name: 'A name has 1 to 100 letters.' } } } })).mockResolvedValue({ ...thanks, name: 'Thank you', shared: true });
    render(<SavedRepliesPage />);
    fireEvent.click(await screen.findByRole('button', { name: 'Edit Thanks' }));
    const form = screen.getByRole('form', { name: 'Edit Thanks' });
    fireEvent.change(within(form).getByLabelText('Name'), { target: { value: 'Thank you' } });
    fireEvent.click(within(form).getByRole('checkbox'));
    fireEvent.click(within(form).getByRole('button', { name: 'Save' }));
    expect(await within(form).findByRole('alert')).toHaveTextContent('Give the reply a name of up to 100 letters.');
    fireEvent.click(within(form).getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(screen.queryByRole('form')).toBeNull());
    expect(api.updateSavedReply).toHaveBeenLastCalledWith('m1', { name: 'Thank you', body: thanks.body, shared: true });
    expect(within(screen.getByRole('region', { name: 'Home mailbox' })).getByText('Thank you')).toBeInTheDocument();
  });

  it('asks before deleting', async () => {
    api.deleteSavedReply.mockResolvedValue(undefined);
    render(<SavedRepliesPage />);
    fireEvent.click(await screen.findByRole('button', { name: 'Delete Our address' }));
    expect(useConfirmStore.getState().title).toBe('Delete Our address?');
    expect(api.deleteSavedReply).not.toHaveBeenCalled();
    useConfirmStore.getState().confirm();
    await waitFor(() => expect(api.deleteSavedReply).toHaveBeenCalledWith('s1'));
    await waitFor(() => expect(screen.queryByText('Our address')).toBeNull());
  });
});
