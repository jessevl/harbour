/**
 * @file useDnd.test.tsx
 * @description The drag hooks and the hint pill in a small screen: a source writes its payload to the store, a target shows the hint and marks itself while an accepted payload hovers, a refused drop does nothing, an accepted one calls its handler once and ends the drag, and a target that is not for the payload stays out of it.
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useDragStore } from '@/stores/dragStore';
import { DropHint } from './DropHint';
import type { DragPayload } from './payload';
import { dragSourceProps, useDropTarget } from './useDnd';

const payload: DragPayload = { kind: 'contact', name: 'Mila Vos', address: 'mila@example.org' };
const transfer = () => ({ setData: vi.fn(), dropEffect: '', effectAllowed: '' });

function Target({ refused, onDrop }: { refused: boolean; onDrop: () => void }) {
  const drop = useDropTarget({ id: 't', verdict: (p) => (p.kind === 'contact' ? { hint: refused ? 'No room' : 'Add Mila', refused } : null), onDrop });
  return <div data-testid="target" {...drop} />;
}
function Other({ onDrop }: { onDrop: () => void }) {
  const drop = useDropTarget({ id: 'o', verdict: () => null, onDrop });
  return <div data-testid="other" {...drop} />;
}

beforeEach(() => useDragStore.getState().end());

describe('drag and drop hooks', () => {
  it('a source carries its Harbour type and a text version, and the store knows the payload', () => {
    render(<div data-testid="src" {...dragSourceProps(payload)} />);
    const dataTransfer = transfer();
    fireEvent.dragStart(screen.getByTestId('src'), { dataTransfer });
    expect(dataTransfer.setData).toHaveBeenCalledWith('application/x-harbour-contact', JSON.stringify(payload));
    expect(dataTransfer.setData).toHaveBeenCalledWith('text/plain', 'Mila Vos <mila@example.org>');
    expect(useDragStore.getState().payload).toEqual(payload);
    fireEvent.dragEnd(screen.getByTestId('src'));
    expect(useDragStore.getState().payload).toBeNull();
  });

  it('an accepted drop shows the hint, marks the target and calls the handler once', () => {
    const onDrop = vi.fn();
    render(
      <>
        <Target refused={false} onDrop={onDrop} />
        <DropHint />
      </>,
    );
    act(() => useDragStore.getState().start(payload));
    fireEvent.dragOver(screen.getByTestId('target'), { dataTransfer: transfer() });
    expect(screen.getByTestId('drop-hint')).toHaveTextContent('Add Mila');
    expect(screen.getByTestId('target')).toHaveAttribute('data-dropping', 'true');
    fireEvent.drop(screen.getByTestId('target'), { dataTransfer: transfer() });
    expect(onDrop).toHaveBeenCalledTimes(1);
    expect(useDragStore.getState().payload).toBeNull();
    expect(screen.queryByTestId('drop-hint')).toBeNull();
  });

  it('a refused target says why and a drop on it does nothing', () => {
    const onDrop = vi.fn();
    render(
      <>
        <Target refused onDrop={onDrop} />
        <DropHint />
      </>,
    );
    act(() => useDragStore.getState().start(payload));
    fireEvent.dragOver(screen.getByTestId('target'), { dataTransfer: transfer() });
    expect(screen.getByTestId('drop-hint')).toHaveTextContent('No room');
    expect(screen.getByTestId('target')).toHaveAttribute('data-refused', 'true');
    fireEvent.drop(screen.getByTestId('target'), { dataTransfer: transfer() });
    expect(onDrop).not.toHaveBeenCalled();
  });

  it('a target the payload is not for ignores it', () => {
    const onDrop = vi.fn();
    render(<Other onDrop={onDrop} />);
    act(() => useDragStore.getState().start(payload));
    fireEvent.dragOver(screen.getByTestId('other'), { dataTransfer: transfer() });
    fireEvent.drop(screen.getByTestId('other'), { dataTransfer: transfer() });
    expect(onDrop).not.toHaveBeenCalled();
    expect(useDragStore.getState().payload).toEqual(payload);
  });
});
