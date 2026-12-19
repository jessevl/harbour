/**
 * @file MoreSection.test.tsx
 * @description More options: closed it shows its summary; a press opens it and scrolls the rows into view clear of the sticky footer; one that opens by itself (openWhen) does not scroll.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { MoreSection } from './MoreSection';

afterEach(() => vi.restoreAllMocks());

describe('MoreSection', () => {
  it('opens on a press and scrolls itself into view above the footer', () => {
    const scroll = vi.fn();
    Element.prototype.scrollIntoView = scroll;
    render(<MoreSection summary="Every week">time zone row</MoreSection>);
    expect(screen.queryByText('time zone row')).toBeNull();
    expect(screen.getByText('Every week')).toBeVisible();
    fireEvent.click(screen.getByRole('button', { name: /More options/ }));
    expect(screen.getByText('time zone row')).toBeVisible();
    expect(scroll).toHaveBeenCalledWith(expect.objectContaining({ block: 'nearest' }));
    expect(screen.getByRole('region', { name: 'More options' })).toHaveStyle({ scrollMarginBottom: '80px' });
    // Closing does not scroll again.
    scroll.mockClear();
    fireEvent.click(screen.getByRole('button', { name: /More options/ }));
    expect(scroll).not.toHaveBeenCalled();
  });
  it('does not scroll when it opens by itself', () => {
    const scroll = vi.fn();
    Element.prototype.scrollIntoView = scroll;
    render(<MoreSection summary="" openWhen>rows</MoreSection>);
    expect(screen.getByText('rows')).toBeVisible();
    expect(scroll).not.toHaveBeenCalled();
  });
});
