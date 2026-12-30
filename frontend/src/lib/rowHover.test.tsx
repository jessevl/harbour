/**
 * @file rowHover.test.tsx
 * @description The hovered row follows a list that moves under a mouse lying still: when the row under it goes, the next one is hovered without a pointer event; a finger leaves nothing behind, and a mouse that left the page hovers nothing.
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { markLeaving } from './leaving';
import { enterRow, followPointer, leaveRow, useRowHovered } from './rowHover';

function Row({ id }: { id: string }) {
  const hovered = useRowHovered(id);
  return <li data-thread={id} onPointerEnter={() => enterRow(id)} onPointerLeave={() => leaveRow(id)}>{hovered ? `${id} hovered` : id}</li>;
}
const List = ({ ids }: { ids: string[] }) => <ul>{ids.map((id) => <Row key={id} id={id} />)}</ul>;

/** jsdom has no layout: what lies under the mouse is the first row that is not hidden. */
const firstRowIsUnderTheMouse = () => {
  document.elementFromPoint = () => document.querySelector('[data-thread]:not([data-leaving])');
};

afterEach(() => {
  Reflect.deleteProperty(document, 'elementFromPoint');
});

describe('the hovered row', () => {
  it('is the next one as soon as the row under a still mouse leaves', () => {
    firstRowIsUnderTheMouse();
    const { rerender } = render(<List ids={['a', 'b', 'c']} />);
    fireEvent.pointerMove(screen.getByText('a'), { clientX: 10, clientY: 10, pointerType: 'mouse' });
    fireEvent.pointerEnter(screen.getByText('a'));
    expect(screen.getByText('a hovered')).toBeInTheDocument();
    act(() => markLeaving(['a']));
    expect(screen.getByText('b hovered')).toBeInTheDocument();
    rerender(<List ids={['b', 'c']} />);
    act(() => markLeaving(['b']));
    expect(screen.getByText('c hovered')).toBeInTheDocument();
  });

  it('is none after a touch, or once the mouse left the page', () => {
    firstRowIsUnderTheMouse();
    render(<List ids={['a', 'b']} />);
    fireEvent.pointerDown(screen.getByText('a'), { clientX: 10, clientY: 10, pointerType: 'touch' });
    act(() => followPointer());
    expect(screen.queryByText(/hovered/)).toBeNull();
    fireEvent.pointerMove(screen.getByText('a'), { clientX: 10, clientY: 10, pointerType: 'mouse' });
    act(() => followPointer());
    expect(screen.getByText('a hovered')).toBeInTheDocument();
    fireEvent.pointerOut(screen.getByText('a hovered'), { relatedTarget: null });
    act(() => followPointer());
    expect(screen.queryByText(/hovered/)).toBeNull();
  });
});
