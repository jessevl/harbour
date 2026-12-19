/**
 * @file SenderAvatar.test.tsx
 * @description A sender's avatar: the coloured initial stays until the logo has loaded (no broken-image flash), a sender without a logo or a failed picture keeps the initial, one domain is fetched once however many avatars show it, Sender logos off asks for nothing, and a card's picture comes before the logo.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Participant } from '@/api/mailTypes';
import { useMailPrefs } from '@/stores/mailPrefsStore';
import { SenderAvatar } from './SenderAvatar';

const api = vi.hoisted(() => ({ senderLogoBlob: vi.fn(), cardPhotoBlob: vi.fn() }));
vi.mock('@/api/senderPictureApi', () => api);

const org = (domain: string): Participant => ({ name: 'Shop', address: `news@${domain}`, me: false, card: '', hue: 'teal', org: domain, photo: '' });

/** An observer that sees every avatar on the screen at once. */
class OnScreen {
  constructor(private readonly seen: IntersectionObserverCallback) {}
  observe(el: Element) {
    this.seen([{ isIntersecting: true, target: el } as IntersectionObserverEntry], this as unknown as IntersectionObserver);
  }
  disconnect() {}
}
const stub = globalThis.IntersectionObserver;
beforeAll(() => {
  let n = 0;
  URL.createObjectURL = () => `blob:test/${++n}`;
  globalThis.IntersectionObserver = OnScreen as unknown as typeof IntersectionObserver;
});
afterAll(() => {
  globalThis.IntersectionObserver = stub;
});
beforeEach(() => {
  api.senderLogoBlob.mockReset();
  api.cardPhotoBlob.mockReset();
  useMailPrefs.setState({ senderLogos: true });
});

describe('SenderAvatar', () => {
  it('keeps the initial until the logo has loaded, then shows the logo over it', async () => {
    api.senderLogoBlob.mockResolvedValue(new Blob(['<svg/>'], { type: 'image/svg+xml' }));
    const { container } = render(<SenderAvatar person={org('one.example')} size={34} />);
    const picture = await screen.findByTestId('sender-picture');
    expect(picture.dataset.shown).toBe('false');
    expect(picture.className).toContain('opacity-0');
    const img = container.querySelector('img');
    expect(img?.getAttribute('alt')).toBe('');
    act(() => void fireEvent.load(img as HTMLImageElement));
    expect(screen.getByTestId('sender-picture').dataset.shown).toBe('true');
    expect(api.senderLogoBlob).toHaveBeenCalledWith('one.example');
  });

  it('keeps the coloured initial when there is no logo or the picture fails', async () => {
    api.senderLogoBlob.mockRejectedValueOnce(new Error('No picture (404).'));
    render(<SenderAvatar person={org('none.example')} />);
    await waitFor(() => expect(api.senderLogoBlob).toHaveBeenCalled());
    expect(screen.queryByTestId('sender-picture')).toBeNull();

    api.senderLogoBlob.mockResolvedValueOnce(new Blob(['x'], { type: 'image/png' }));
    const { container } = render(<SenderAvatar person={org('broken.example')} />);
    await screen.findByTestId('sender-picture');
    act(() => void fireEvent.error(container.querySelector('img') as HTMLImageElement));
    expect(container.querySelector('[data-testid="sender-picture"]')).toBeNull();
  });

  it('fetches one domain once, however many avatars show it', async () => {
    api.senderLogoBlob.mockResolvedValue(new Blob(['<svg/>'], { type: 'image/svg+xml' }));
    render(
      <>
        <SenderAvatar person={org('many.example')} />
        <SenderAvatar person={org('many.example')} />
        <SenderAvatar person={org('many.example')} />
      </>,
    );
    await waitFor(() => expect(screen.getAllByTestId('sender-picture')).toHaveLength(3));
    expect(api.senderLogoBlob).toHaveBeenCalledTimes(1);
  });

  it('asks for nothing while Sender logos is off', async () => {
    useMailPrefs.setState({ senderLogos: false });
    render(<SenderAvatar person={org('off.example')} />);
    await act(async () => {});
    expect(api.senderLogoBlob).not.toHaveBeenCalled();
    expect(screen.queryByTestId('sender-picture')).toBeNull();
  });

  it('shows the picture on the sender’s card before the logo', async () => {
    api.cardPhotoBlob.mockResolvedValue(new Blob(['x'], { type: 'image/jpeg' }));
    render(<SenderAvatar person={{ ...org('card.example'), photo: '/api/contacts/cards/abc/photo' }} />);
    await screen.findByTestId('sender-picture');
    expect(api.cardPhotoBlob).toHaveBeenCalledWith('/api/contacts/cards/abc/photo');
    expect(api.senderLogoBlob).not.toHaveBeenCalled();
  });
});
