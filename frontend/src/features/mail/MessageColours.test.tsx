/**
 * @file MessageColours.test.tsx
 * @description "Show original colours" is offered only for designed mail in the dark theme, toggles the sender's choice on the device, and asks the server for the light document when on.
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useMailPrefs } from '@/stores/mailPrefsStore';
import { useMessageColours } from './MessageColours';

vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => <span /> }));

function Probe({ address }: { address: string }) {
  const c = useMessageColours(address);
  return (
    <div>
      {c.button}
      <span data-testid="original">{String(c.original)}</span>
      <button type="button" onClick={() => c.onDesigned(true)}>designed</button>
    </div>
  );
}

beforeEach(() => useMailPrefs.setState({ originalColours: [] }));
afterEach(() => document.documentElement.classList.remove('dark'));

describe('useMessageColours', () => {
  it('offers nothing in the light theme', () => {
    render(<Probe address="a@x.example" />);
    fireEvent.click(screen.getByText('designed'));
    expect(screen.queryByTestId('original-colours')).toBeNull();
  });
  it('offers nothing for mail that is not designed', () => {
    document.documentElement.classList.add('dark');
    render(<Probe address="a@x.example" />);
    expect(screen.queryByTestId('original-colours')).toBeNull();
  });
  it('toggles and remembers the sender in the dark theme', () => {
    document.documentElement.classList.add('dark');
    render(<Probe address="News@x.example" />);
    fireEvent.click(screen.getByText('designed'));
    const button = screen.getByRole('button', { name: 'Show original colours' });
    act(() => void fireEvent.click(button));
    expect(screen.getByTestId('original')).toHaveTextContent('true');
    expect(useMailPrefs.getState().originalColours).toEqual(['news@x.example']);
    expect(screen.getByRole('button', { name: 'Adapt colours to the dark theme' })).toHaveAttribute('aria-pressed', 'true');
  });
});
