/**
 * @file mail.test.tsx
 * @description The reader's parts without a server: a message body blocks remote images until the sender is allowed (the allow call is made, the body is read again and the line offers "Hide"), shows plain text in Literata and HTML in a frame with the sandbox of docs/api/mail.md, and the seed's conversation folds to lines with "Show 1 more message", and the newest open.
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { MessageBody as Body, MessageRow, Participant, ThreadDetail } from '@/api/mailTypes';
import { dropBody, emptyDeviceMail, openBody, sealBody } from '@/sync/mail/deviceMail';
import { MessageBody } from './MessageBody';
import { ThreadView } from './ThreadView';

const api = vi.hoisted(() => ({ getBody: vi.fn(), putSenderImages: vi.fn(), downloadAttachment: vi.fn(), openPdfInTab: vi.fn(), pictureBlob: vi.fn() }));
const navigate = vi.hoisted(() => vi.fn());
// The sealing itself is tested in sync/mail/deviceMail.test.ts (Node's WebCrypto); jsdom's realm cannot hand its buffers to it, so this file keeps copies in a map.
const device = vi.hoisted(() => {
  const held = new Map<string, unknown>();
  return { held, sealBody: vi.fn(async (message: string, _thread: string, _account: string, b: unknown) => void held.set(message, b)), openBody: vi.fn(async (message: string) => held.get(message)), dropBody: vi.fn(async (message: string) => void held.delete(message)), emptyDeviceMail: vi.fn(async () => held.clear()) };
});
vi.mock('@/sync/mail/deviceMail', () => device);
vi.mock('@/api/mailApi', () => api);
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => navigate }));
vi.mock('@frameer/components', () => ({ toastError: vi.fn(), ChromeIcon: () => <span /> }));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => <span /> }));

function body(over: Partial<Body> = {}): Body {
  return { id: 'm', format: 'text', html: '<!doctype html><p>Hello</p>', text: 'Dear parents,\n\nSee https://school.example/page.', quoted: { folded: false }, images: { remote: 0, blocked: false, sender: 'info@rozenhoek.example' }, trackers: { pixels: 0, links: 0 }, attachments: [], unsubscribe: null, cached: true, height: 300, truncated: false, ...over };
}

beforeEach(() => {
  vi.clearAllMocks();
});

describe('MessageBody offline', () => {
  const offline = () => Object.assign(new Error('Failed to fetch'), { status: 0 });

  it('seals the body the server sent and opens it from the device when there is no connection', async () => {
    await emptyDeviceMail();
    api.getBody.mockResolvedValueOnce(body({ text: 'The football moves to 17:00.' }));
    const first = render(<MessageBody message="m9" thread="t9" account="a" subject="Letter" sender="Koos" />);
    expect(await screen.findByTestId('message-text')).toHaveTextContent('The football moves to 17:00.');
    await waitFor(() => expect(device.held.has('m9')).toBe(true));
    first.unmount();
    api.getBody.mockRejectedValue(offline());
    render(<MessageBody message="m9" thread="t9" account="a" subject="Letter" sender="Koos" />);
    expect(await screen.findByTestId('message-text')).toHaveTextContent('The football moves to 17:00.');
  });

  it('says "Not on this device yet" for a mail never opened, and forgets a body the server says is gone', async () => {
    await emptyDeviceMail();
    api.getBody.mockRejectedValue(offline());
    render(<MessageBody message="never" thread="t1" account="a" subject="Letter" sender="Koos" />);
    expect(await screen.findByTestId('body-not-on-device')).toHaveTextContent('Not on this device yet');
  });

  it('drops the copy when the server answers 404 for it', async () => {
    await emptyDeviceMail();
    await sealBody('gone', 't1', 'a', body());
    api.getBody.mockRejectedValue(Object.assign(new Error('missing'), { status: 404 }));
    render(<MessageBody message="gone" thread="t1" account="a" subject="Letter" sender="Koos" />);
    await screen.findByText(/could not be opened/);
    await waitFor(() => expect(dropBody).toHaveBeenCalledWith('gone'));
    expect(await openBody('gone')).toBeUndefined();
  });
});

describe('MessageBody', () => {
  it('draws plain text itself, in Literata, with a link that opens in a new tab', async () => {
    api.getBody.mockResolvedValue(body());
    render(<MessageBody message="m" subject="Letter" sender="De Rozenhoek" />);
    const text = await screen.findByTestId('message-text');
    expect(text.className).toContain('--font-reading');
    const link = screen.getByRole('link', { name: 'https://school.example/page' });
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
    expect(screen.queryByTestId('message-frame')).not.toBeInTheDocument();
  });

  it('puts HTML in a frame that may run scripts (the server\'s height reporter only) and open pop-ups, never the page\'s origin', async () => {
    api.getBody.mockResolvedValue(body({ format: 'html' }));
    render(<MessageBody message="m" subject="Letter" sender="De Rozenhoek" />);
    const frame = await screen.findByTestId('message-frame');
    expect(frame).toHaveAttribute('sandbox', 'allow-scripts allow-popups allow-popups-to-escape-sandbox');
    expect(frame).toHaveAttribute('srcdoc', '<!doctype html><p>Hello</p>');
    expect(frame).not.toHaveAttribute('sandbox', expect.stringContaining('allow-same-origin'));
  });

  it('sizes the frame to the height its page reports, and ignores anyone else', async () => {
    api.getBody.mockResolvedValue(body({ format: 'html', height: 300 }));
    render(<MessageBody message="m" subject="Letter" sender="De Rozenhoek" />);
    const frame = (await screen.findByTestId('message-frame')) as HTMLIFrameElement;
    expect(frame.style.height).toBe('300px');
    fireEvent(window, new MessageEvent('message', { data: { harbourMailHeight: 1500 }, source: window }));
    expect(frame.style.height).toBe('300px');
    // The reporter posts again on every change, so the test does too: the body can arrive twice and the frame be drawn
    // again, and a report sent before the frame's listener is set is simply missed, as it would be in a browser.
    await waitFor(() => {
      const shown = screen.getByTestId('message-frame') as HTMLIFrameElement;
      fireEvent(window, new MessageEvent('message', { data: { harbourMailHeight: 1500 }, source: shown.contentWindow }));
      expect(shown.style.height).toBe('1500px');
    });
  });

  it('keeps remote images blocked until the sender is allowed, then offers to block again', async () => {
    api.getBody.mockResolvedValueOnce(body({ images: { remote: 4, blocked: true, sender: 'info@rozenhoek.example' } })).mockResolvedValue(body({ images: { remote: 4, blocked: false, sender: 'info@rozenhoek.example' } }));
    api.putSenderImages.mockResolvedValue(undefined);
    render(<MessageBody message="m" subject="Letter" sender="De Rozenhoek" />);
    expect(await screen.findByText(/^Pictures off/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Show pictures from De Rozenhoek' }));
    await waitFor(() => expect(api.putSenderImages).toHaveBeenCalledWith('info@rozenhoek.example', true));
    expect(await screen.findByText(/^Pictures on/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Hide pictures from De Rozenhoek' })).toBeInTheDocument();
  });

  it('counts the trackers that were removed and opens each attachment the way its kind says', async () => {
    api.getBody.mockResolvedValue(
      body({
        trackers: { pixels: 1, links: 3 },
        attachments: [
          { part: '2', name: 'Rota.pdf', type: 'application/pdf', size: 48211, inline: false },
          { part: '3', name: 'Plan.zip', type: 'application/zip', size: 100, inline: false },
          { part: '4', name: 'Logo.svg', type: 'image/svg+xml', size: 100, inline: false },
        ],
      }),
    );
    api.downloadAttachment.mockResolvedValue(undefined);
    api.openPdfInTab.mockResolvedValue(undefined);
    render(<MessageBody message="m" subject="Letter" sender="Koos" />);
    expect(await screen.findByText('4 trackers blocked')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /Rota.pdf/ }));
    expect(api.openPdfInTab).toHaveBeenCalledWith('m', '2', 'Rota.pdf');
    fireEvent.click(screen.getByRole('button', { name: /Plan.zip/ }));
    fireEvent.click(screen.getByRole('button', { name: /Logo.svg/ }));
    expect(api.downloadAttachment).toHaveBeenCalledWith('m', '3', 'Plan.zip');
    expect(api.downloadAttachment).toHaveBeenCalledWith('m', '4', 'Logo.svg');
    expect(api.openPdfInTab).toHaveBeenCalledTimes(1);
  });
});

const person = (name: string, me = false): Participant => ({ name, address: `${name.toLowerCase()}@example.org`, me, card: '', hue: null });

function message(n: number): MessageRow {
  return { id: `m${n}`, messageId: `<m${n}>`, from: person(n === 2 ? 'Jelle' : 'Koos', n === 2), to: [person('Jelle', true), person('Mila')], cc: [], date: `2026-11-0${n}T20:14:00+01:00`, snippet: `message ${n}`, seen: true, flagged: false, answered: false, folder: 'inbox', attachments: [], findings: [] };
}

const detail: ThreadDetail = {
  thread: { id: 't', account: 'a', subject: 'Car pool', who: 'Koos, you', participants: [], count: 4, unread: false, lastDate: '2026-11-04T20:14:00+01:00', snippet: '', chip: '', chipManual: false, inbox: true, folders: ['inbox'], hasAttachments: false, findings: { offered: 0, accepted: 0, kinds: [], line: '' }, muted: false, draft: false, flagged: false, home: false, snoozedUntil: '', woke: false },
  messages: [1, 2, 3, 4].map(message),
  findings: [{ id: 'f1', thread: 't', message: 'm4', kind: 'event', state: 'offered', confidence: 1, evidence: '', event: null, invite: null, ics: null, match: null, result: null, drift: null, supersededBy: null }],
  events: [],
};

describe('ThreadView', () => {
  beforeEach(() => api.getBody.mockResolvedValue(body()));

  it('folds four messages to two lines, one hidden and the newest open', async () => {
    render(<ThreadView detail={detail} />);
    expect(screen.getAllByTestId('message-line')).toHaveLength(2);
    expect(screen.getAllByTestId('message-open')).toHaveLength(1);
    fireEvent.click(screen.getByRole('button', { name: 'Show 1 more message' }));
    expect(screen.getAllByTestId('message-line')).toHaveLength(3);
    expect(screen.queryByRole('button', { name: /more message/ })).not.toBeInTheDocument();
    await screen.findByTestId('message-text');
  });

  it('opens a line into a card when pressed', async () => {
    render(<ThreadView detail={detail} />);
    fireEvent.click(screen.getAllByTestId('message-line')[0] as HTMLElement);
    expect(screen.getAllByTestId('message-open')).toHaveLength(2);
    await waitFor(() => expect(api.getBody).toHaveBeenCalledTimes(2));
  });

  it('says each message is folded or open, and folds an open one from its chevron or a press on its head', async () => {
    render(<ThreadView detail={detail} />);
    expect(screen.getAllByTestId('message-line')[0]).toHaveAttribute('aria-expanded', 'false');
    fireEvent.click(screen.getAllByTestId('message-line')[0] as HTMLElement);
    expect(screen.getAllByTestId('message-open')).toHaveLength(2);
    const folds = screen.getAllByTestId('message-fold');
    expect(folds[0]).toHaveAttribute('aria-expanded', 'true');
    fireEvent.click(folds[0] as HTMLElement);
    expect(screen.getAllByTestId('message-open')).toHaveLength(1);
    // The newest folds too, from a press on its head, and opens again.
    fireEvent.click(screen.getByTestId('message-head'));
    expect(screen.queryByTestId('message-open')).not.toBeInTheDocument();
    expect(screen.getAllByTestId('message-line')).toHaveLength(3);
    fireEvent.click(screen.getAllByTestId('message-line')[2] as HTMLElement);
    expect(screen.getAllByTestId('message-open')).toHaveLength(1);
    await screen.findAllByTestId('message-text');
  });

  it('keeps a message open when its head is pressed on a name or a button', () => {
    render(<ThreadView detail={detail} />);
    const head = screen.getByTestId('message-head');
    fireEvent.click(within(head).getAllByRole('button', { name: /contact card|Koos/ })[0] as HTMLElement);
    fireEvent.click(within(head).getAllByTestId('header-address')[0] as HTMLElement);
    expect(screen.getAllByTestId('message-open')).toHaveLength(1);
  });

  it('the reply field says who it is to', () => {
    render(<ThreadView detail={detail} />);
    expect(screen.getByRole('button', { name: 'Reply to Koos' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'Reply all to Koos and Mila' })).toBeEnabled();
  });
});
