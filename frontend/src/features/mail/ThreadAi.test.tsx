/**
 * @file ThreadAi.test.tsx
 * @description Compass's pieces on the open thread: the gist shows on the AI mark only above four mails or more; the line about the newest mail shows where there is no gist; quick replies start the reply with the chip's words (never send) and go once a reply is started or the newest mail is the reader's; the recipe offers Add to meals to adults, lists the evenings with what they hold, and plans the dish on a free one through the meals queue.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { MessageRow, Participant, ThreadDetail } from '@/api/mailTypes';
import { useAuthStore } from '@/stores/authStore';
import { useComposeStore } from '@/stores/composeStore';
import { useComposeWindowStore } from '@/stores/composeWindowStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { QuickReplies, ThreadGist, ThreadLine } from './ThreadAi';
import { RecipeCard } from './RecipeCard';

const start = vi.fn<(...args: unknown[]) => Promise<boolean>>(() => Promise.resolve(true));
const queueMeal = vi.fn<(...args: unknown[]) => Promise<void>>(() => Promise.resolve());
const getRange = vi.fn<(...args: unknown[]) => Promise<unknown>>(() => Promise.resolve({ status: 'ok', answer: { meals: [{ id: 'x', date: '2026-11-09', dish: 'Pasta', cook: '', verb: 'cooks', anyone: false, noCooking: false, reason: '' }] } }));

vi.mock('./replyStart', () => ({ useStartDraft: () => start }));
vi.mock('@/sync/dav/operations', () => ({ queueMeal: (...args: unknown[]) => queueMeal(...args) }));
vi.mock('@/api/calendarApi', () => ({ getRange: (...args: unknown[]) => getRange(...args) }));
vi.mock('@/lib/useToday', () => ({ useToday: () => '2026-11-09' }));
vi.mock('@frameer/components', () => ({ toastSuccess: vi.fn(), toastError: vi.fn() }));
vi.mock('@frameer/shell/AppLink', () => ({ AppLink: ({ children, href }: { children: React.ReactNode; href: string }) => <a href={href}>{children}</a> }));

const person = (name: string, me = false): Participant => ({ name, address: `${name.toLowerCase()}@example.org`, me, card: '', hue: null });
const message = (n: number, me = false): MessageRow => ({ id: `m${n}`, messageId: `<m${n}>`, from: person(me ? 'Jelle' : 'Koos', me), to: [], cc: [], date: '2026-11-04T20:14:00+01:00', snippet: '', seen: true, flagged: false, answered: false, folder: 'inbox', attachments: [], findings: [] });

function detail(n: number, ai: ThreadDetail['ai']): ThreadDetail {
  return {
    thread: { id: 't', account: 'a', subject: 'Car pool', who: 'Koos', participants: [], count: n, unread: false, lastDate: '', snippet: '', chip: '', chipManual: false, inbox: true, folders: [], hasAttachments: false, findings: { offered: 0, accepted: 0, kinds: [], line: '' }, muted: false, draft: false, flagged: false, home: false, snoozedUntil: '', woke: false },
    messages: Array.from({ length: n }, (_, i) => message(i + 1)),
    findings: [],
    events: [],
    ...(ai ? { ai } : {}),
  };
}

const gist = { text: 'Koos asks who drives to football on Wednesday. Anna drives back. You still have to say whether you drive there.', model: 'Qwen3.5-4B' };
const replies = { message: 'm4', replies: ['Yes, I can drive', 'Not this week'], model: 'Qwen3.5-4B' };

beforeEach(() => {
  vi.clearAllMocks();
  useComposeWindowStore.setState({ inline: null });
  useComposeStore.setState({ drafts: [] });
});

describe('ThreadGist', () => {
  it('shows the gist on the AI mark above four mails, whole', () => {
    render(<ThreadGist detail={detail(4, { gist })} />);
    expect(screen.getByTestId('thread-gist')).toHaveTextContent('Gist by AI');
    expect(screen.getByTestId('thread-gist')).toHaveTextContent(gist.text);
    // Two or three sentences: never clamped to a line.
    expect(screen.getByTestId('thread-gist')).not.toHaveAttribute('data-lines');
  });
  it('shows nothing for a shorter thread or without a gist', () => {
    const { container } = render(<ThreadGist detail={detail(3, { gist })} />);
    render(<ThreadGist detail={detail(5, undefined)} />, { container });
    expect(screen.queryByTestId('thread-gist')).toBeNull();
  });
});

describe('ThreadLine', () => {
  const lined = (n: number, ai?: ThreadDetail['ai']): ThreadDetail => {
    const d = detail(n, ai);
    return { ...d, thread: { ...d.thread, aiLine: { text: 'The lessons move to another pool.', model: 'Qwen3.5-4B' } } };
  };
  it('says what is in an opened mail, in the Inbox too', () => {
    render(<ThreadLine detail={lined(1)} />);
    expect(screen.getByTestId('thread-line')).toHaveTextContent('In it');
    expect(screen.getByTestId('thread-line')).toHaveTextContent('The lessons move to another pool.');
  });
  it('gives way to the gist, and is not there without a line', () => {
    const { container } = render(<ThreadLine detail={lined(4, { gist })} />);
    render(<ThreadLine detail={detail(1, undefined)} />, { container });
    expect(screen.queryByTestId('thread-line')).toBeNull();
  });
});

describe('QuickReplies', () => {
  it('starts the reply with the chosen words', () => {
    const d = detail(4, { replies });
    render(<QuickReplies detail={d} message={d.messages[3] ?? message(4)} />);
    fireEvent.click(screen.getByRole('button', { name: /Not this week/ }));
    expect(start).toHaveBeenCalledWith('reply', d.messages[3], 'Not this week');
  });
  it('goes once a reply is being written, and is not for another mail', () => {
    const d = detail(4, { replies });
    useComposeWindowStore.setState({ inline: { thread: 't', draft: 'd1' } });
    const { container } = render(<QuickReplies detail={d} message={message(4)} />);
    useComposeWindowStore.setState({ inline: null });
    render(<QuickReplies detail={d} message={message(3)} />, { container });
    render(<QuickReplies detail={d} message={message(4, true)} />, { container });
    expect(screen.queryByTestId('quick-replies')).toBeNull();
  });
});

describe('RecipeCard', () => {
  const recipe = { message: 'm1', title: 'Pumpkin soup', servings: 4, ingredients: ['1 pumpkin', '1 onion'], steps: ['Cook', 'Blend'], model: 'Qwen3.5-4B' };
  beforeEach(() => {
    useAuthStore.setState({ me: { id: 'u1' } } as never);
    useHouseholdStore.setState({ household: { timeZone: 'Europe/Amsterdam', people: [{ id: 'u1', role: 'adult' }] } } as never);
  });

  it('plans the dish on a free evening', async () => {
    render(<RecipeCard recipe={recipe} />);
    expect(screen.getByTestId('recipe')).toHaveTextContent('Serves 4 · 2 ingredients · 2 steps');
    fireEvent.click(screen.getByRole('button', { name: /Add to meals/ }));
    const taken = await screen.findByRole('button', { name: /Pasta/ });
    expect(taken).toBeDisabled();
    fireEvent.click(screen.getByRole('button', { name: /Tue 10 Nov: free/ }));
    await waitFor(() => expect(queueMeal).toHaveBeenCalledWith({ date: '2026-11-10', dish: 'Pumpkin soup', cook: 'u1', verb: 'cooks', anyone: false, noCooking: false, reason: '' }));
    expect(await screen.findByRole('status')).toHaveTextContent('On the menu Tue 10 Nov');
  });

  it('offers nothing to add for a kid', () => {
    useHouseholdStore.setState({ household: { timeZone: 'Europe/Amsterdam', people: [{ id: 'u1', role: 'kid' }] } } as never);
    render(<RecipeCard recipe={recipe} />);
    expect(screen.queryByRole('button', { name: /Add to meals/ })).toBeNull();
  });
});
