/**
 * @file SearchHits.test.tsx
 * @description The hits of a search are driven from the keyboard: j and ArrowDown go to the next hit, k and ArrowUp to the previous, Enter (a click) opens, and Escape puts the focus back in the field.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { SearchHit } from '@/api/mailTypes';
import { focusFirstHit } from '@/lib/searchHits';
import { SearchHits } from './SearchHits';

const hit = (n: number): SearchHit => ({ message: `m${n}`, thread: `t${n}`, subject: `Subject ${n}`, snippet: `Snippet ${n}`, date: '2026-11-09T07:40:00Z', from: { name: `Sender ${n}`, address: `s${n}@x.test`, me: false, hue: 'gray' } } as unknown as SearchHit);

function show(onOpen = vi.fn()) {
  const view = render(
    <section aria-label="Search results">
      <input type="search" aria-label="Search mail" />
      <SearchHits hits={[hit(1), hit(2), hit(3)]} thread="" today="2026-11-30" onOpen={onOpen} />
    </section>,
  );
  return { ...view, onOpen };
}

describe('SearchHits', () => {
  it('marks the searched words in the subject and the snippet', () => {
    render(<SearchHits hits={[{ ...hit(1), subject: 'Play date with Koos', snippet: 'koos says hi' }]} thread="" today="2026-11-30" q="koos" onOpen={vi.fn()} />);
    const marks = document.querySelectorAll('mark');
    expect([...marks].map((m) => m.textContent)).toEqual(['Koos', 'koos']);
  });

  it('shows a paperclip on a hit whose message has an attachment', () => {
    render(<SearchHits hits={[{ ...hit(1), hasAttachments: true }, hit(2)]} thread="" today="2026-11-30" onOpen={vi.fn()} />);
    expect(screen.getAllByTestId('hit-attach')).toHaveLength(1);
  });

  it('moves with j, k and the arrows, never past either end, and opens a hit with a click', () => {
    const { onOpen, container } = show();
    focusFirstHit(container.querySelector('section'));
    const hits = screen.getAllByTestId('search-hit');
    expect(hits[0]).toHaveFocus();
    fireEvent.keyDown(hits[0] as HTMLElement, { key: 'j' });
    expect(hits[1]).toHaveFocus();
    fireEvent.keyDown(hits[1] as HTMLElement, { key: 'ArrowDown' });
    fireEvent.keyDown(hits[2] as HTMLElement, { key: 'j' });
    expect(hits[2]).toHaveFocus();
    fireEvent.keyDown(hits[2] as HTMLElement, { key: 'k' });
    fireEvent.keyDown(hits[1] as HTMLElement, { key: 'ArrowUp' });
    expect(hits[0]).toHaveFocus();
    fireEvent.keyDown(hits[0] as HTMLElement, { key: 'k' });
    expect(hits[0]).toHaveFocus();
    fireEvent.click(hits[1] as HTMLElement);
    expect(onOpen).toHaveBeenCalledWith(expect.objectContaining({ thread: 't2' }));
  });

  it('goes back to the field on Escape', () => {
    const { container } = show();
    focusFirstHit(container.querySelector('section'));
    fireEvent.keyDown(screen.getAllByTestId('search-hit')[0] as HTMLElement, { key: 'Escape' });
    expect(screen.getByRole('searchbox', { name: 'Search mail' })).toHaveFocus();
  });
});
