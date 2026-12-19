/**
 * @file HarbourMark.test.tsx
 * @description The Harbour mark renders an svg: named with its label, decorative without one, glass or flat by size, and marked while syncing.
 * Used by: the test run.
 */
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { HarbourMark } from './HarbourMark';

describe('HarbourMark', () => {
  it('renders an svg with its label', () => {
    render(<HarbourMark label="Harbour" />);
    const svg = screen.getByRole('img', { name: 'Harbour' });
    expect(svg.tagName.toLowerCase()).toBe('svg');
  });

  it('escapes a label so it cannot add markup', () => {
    const { container } = render(<HarbourMark label={'x" onload="alert(1)"><script>'} />);
    expect(container.querySelector('script')).toBeNull();
    expect(container.querySelector('svg')?.getAttribute('aria-label')).toBe('x" onload="alert(1)"><script>');
    expect(container.querySelector('svg')?.hasAttribute('onload')).toBe(false);
  });

  it('is decorative without a label', () => {
    const { container } = render(<HarbourMark />);
    expect(container.querySelector('svg')).toHaveAttribute('aria-hidden', 'true');
    expect(screen.queryByRole('img')).toBeNull();
  });

  it('draws the glass card from 48 px and the flat card below, and marks syncing', () => {
    const big = render(<HarbourMark size={64} />);
    const small = render(<HarbourMark size={28} syncing />);
    expect(big.container.querySelector('filter')).not.toBeNull();
    expect(small.container.querySelector('filter')).toBeNull();
    expect(small.container.querySelector('.harbour-mark')).toHaveAttribute('data-syncing', 'true');
    expect(small.container.querySelectorAll('.m1')).toHaveLength(1);
  });
});
