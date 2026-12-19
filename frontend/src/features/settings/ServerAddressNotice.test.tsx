/**
 * @file ServerAddressNotice.test.tsx
 * @description The admin's server address line: hidden while the config loads and when the address is this page's origin, shown when none is set or it is another one.
 */
import { render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { useConfigStore } from '@/stores/configStore';
import { ServerAddressNotice } from './ServerAddressNotice';

function withConfig(publicUrl: string, isLoading = false) {
  useConfigStore.setState((state) => ({ isLoading, config: { ...state.config, publicUrl } }));
}

afterEach(() => withConfig('', true));

describe('ServerAddressNotice', () => {
  it('shows nothing while the config loads', () => {
    withConfig('', true);
    render(<ServerAddressNotice />);
    expect(screen.queryByTestId('server-address-notice')).not.toBeInTheDocument();
  });

  it('shows nothing when the address is the one this browser uses', () => {
    withConfig(window.location.origin);
    render(<ServerAddressNotice />);
    expect(screen.queryByTestId('server-address-notice')).not.toBeInTheDocument();
  });

  it('says when no address is set', () => {
    withConfig('');
    render(<ServerAddressNotice />);
    expect(screen.getByTestId('server-address-notice')).toHaveTextContent('No server address is set');
  });

  it('says when the address is another one', () => {
    withConfig('https://elsewhere.example.org');
    render(<ServerAddressNotice />);
    expect(screen.getByTestId('server-address-notice')).toHaveTextContent('the server address is https://elsewhere.example.org');
  });
});
