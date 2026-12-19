/**
 * @file ThreadPane.test.tsx
 * @description The open thread starts its conversation afresh for every thread (nothing opened or shown in one, such as "Show N more", carries into the next), and a thread without a subject is named "(No subject)".
 */
import { useState } from 'react';
import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { MessageRow, ThreadDetail, ThreadRow } from '@/api/mailTypes';
import { useMailStore } from '@/stores/mailStore';
import { ThreadPane } from './ThreadPane';

const mounts = vi.hoisted(() => ({ count: 0 }));
vi.mock('@/api/mailApi', () => ({ subscribeMail: vi.fn(() => () => undefined) }));
vi.mock('./ThreadView', () => ({
  ThreadView: () => {
    const [n] = useState(() => (mounts.count += 1));
    return <p data-testid="conversation-mount">{n}</p>;
  },
}));
vi.mock('./ThreadHeader', () => ({ ThreadHeader: () => null }));
vi.mock('./FoundCard', () => ({ FoundCard: () => null }));
vi.mock('./MessageBody', () => ({ MessageBody: () => null }));
vi.mock('./InlineCompose', () => ({ ReplyFoot: () => null }));

const detail = (id: string, subject = id): ThreadDetail => ({ thread: { id, subject } as ThreadRow, messages: [{ id: `${id}-1` } as MessageRow, { id: `${id}-2` } as MessageRow], findings: [], events: [] });

beforeEach(() => {
  mounts.count = 0;
  useMailStore.setState({ open: vi.fn(() => Promise.resolve()) });
});

describe('ThreadPane', () => {
  it('draws the conversation afresh for the next thread', () => {
    useMailStore.setState({ detail: detail('t1'), detailId: 't1', detailFailed: false });
    const { rerender } = render(<ThreadPane thread="t1" />);
    expect(screen.getByTestId('conversation-mount')).toHaveTextContent('1');
    useMailStore.setState({ detail: detail('t2'), detailId: 't2' });
    rerender(<ThreadPane thread="t2" />);
    expect(screen.getByTestId('conversation-mount')).toHaveTextContent('2');
  });

  it('names a thread without a subject "(No subject)"', () => {
    useMailStore.setState({ detail: detail('t3', '  '), detailId: 't3', detailFailed: false });
    render(<ThreadPane thread="t3" />);
    expect(screen.getByRole('article', { name: '(No subject)' })).toBeInTheDocument();
  });
});
