/**
 * @file ImageBar.test.tsx
 * @description The pictures-and-trackers line: Show allows the sender's pictures, and on a phone the button is 44 px both ways (a 42 px wide "Show" failed mail-keys-search.spec.ts's 44 px check).
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { ImageBar } from './ImageBar';

const notice = { text: 'Pictures off · 1 tracker blocked', action: { text: 'Show', label: 'Show pictures from De Rozenhoek', address: 'nieuwsbrief@rozenhoek.example', allow: true } };

describe('ImageBar', () => {
  it('allows the sender’s pictures from Show', () => {
    const onAllow = vi.fn();
    render(<ImageBar notice={notice} onAllow={onAllow} />);
    expect(screen.getByTestId('image-bar')).toHaveTextContent('Pictures off · 1 tracker blocked · Show');
    fireEvent.click(screen.getByRole('button', { name: 'Show pictures from De Rozenhoek' }));
    expect(onAllow).toHaveBeenCalledWith('nieuwsbrief@rozenhoek.example', true);
  });

  it('makes Show a 44 px target both ways on a phone', () => {
    render(<ImageBar notice={notice} onAllow={vi.fn()} />);
    const show = screen.getByRole('button', { name: 'Show pictures from De Rozenhoek' });
    expect(show.className).toContain('max-md:min-h-11');
    expect(show.className).toContain('max-md:min-w-11');
  });

  it('has the words only when there are no pictures to allow', () => {
    render(<ImageBar notice={{ text: '1 tracker blocked', action: null }} onAllow={vi.fn()} />);
    expect(screen.getByTestId('image-bar')).toHaveTextContent('1 tracker blocked');
    expect(screen.queryByRole('button')).toBeNull();
  });
});
