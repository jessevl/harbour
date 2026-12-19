/**
 * @file MailLinksCard.test.tsx
 * @description Settings › Mail accounts › Mail links: the row opens in place; its button asks the browser to open `mailto:` links at `/mail/compose?to=%s` and then says what to look for; a browser that refuses is told about https; a browser without the feature is told so and gets no button.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { MailLinksCard } from './MailLinksCard';

function withHandler(fn: ((scheme: string, url: string) => void) | undefined) {
  Object.defineProperty(navigator, 'registerProtocolHandler', { configurable: true, value: fn });
}

afterEach(() => withHandler(undefined));

describe('MailLinksCard', () => {
  it('says what the browser will ask, and asks it for mailto links', () => {
    const register = vi.fn();
    withHandler(register);
    render(<MailLinksCard />);
    fireEvent.click(screen.getByRole('button', { name: /Mail links/ }));
    expect(screen.getByText(/Allow .* to open email links\?/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Open mail links in Harbour' }));
    expect(register).toHaveBeenCalledWith('mailto', `${window.location.origin}/mail/compose?to=%s`);
    expect(screen.getByRole('status')).toHaveTextContent('If you allowed it');
  });

  it('says so when the browser will not ask', () => {
    withHandler(() => {
      throw new DOMException('insecure', 'SecurityError');
    });
    render(<MailLinksCard />);
    fireEvent.click(screen.getByRole('button', { name: /Mail links/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Open mail links in Harbour' }));
    expect(screen.getByRole('alert')).toHaveTextContent('https');
  });

  it('offers nothing in a browser without the feature', () => {
    withHandler(undefined);
    render(<MailLinksCard />);
    fireEvent.click(screen.getByRole('button', { name: /Mail links/ }));
    expect(screen.queryByRole('button', { name: 'Open mail links in Harbour' })).toBeNull();
    expect(screen.getByText(/does not let a web app open mail links/)).toBeInTheDocument();
  });
});
