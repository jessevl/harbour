/**
 * @file dropAttach.test.ts
 * @description A file dropped on a mail or its thread attaches: the drag is accepted while it carries files, a drop the editor already took is left alone, and attaching waits for the draft to open.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useComposeStore } from '@/stores/composeStore';
import { attachWhenOpen, filesDropProps } from './dropAttach';

const event = (over: Record<string, unknown>) => ({ defaultPrevented: false, preventDefault: vi.fn(), dataTransfer: { types: ['Files'], files: [new File(['x'], 'a.txt')] }, ...over }) as never;

describe('filesDropProps', () => {
  it('accepts a drag with files and hands over the dropped files', () => {
    const onFiles = vi.fn();
    const props = filesDropProps(onFiles);
    const over = event({});
    props.onDragOver(over);
    expect((over as { preventDefault: () => void }).preventDefault).toHaveBeenCalled();
    props.onDrop(event({}));
    expect(onFiles).toHaveBeenCalledWith([expect.objectContaining({ name: 'a.txt' })]);
  });
  it('leaves text drags and drops the editor took', () => {
    const onFiles = vi.fn();
    const props = filesDropProps(onFiles);
    props.onDrop(event({ dataTransfer: { types: ['text/plain'], files: [] } }));
    props.onDrop(event({ defaultPrevented: true }));
    expect(onFiles).not.toHaveBeenCalled();
  });
});

describe('attachWhenOpen', () => {
  beforeEach(() => useComposeStore.setState({ draft: null, status: 'idle' }));
  it('waits for the draft, then attaches', () => {
    const attach = vi.fn().mockResolvedValue(undefined);
    useComposeStore.setState({ attach });
    const files = [new File(['x'], 'a.txt')];
    attachWhenOpen(files);
    expect(attach).not.toHaveBeenCalled();
    useComposeStore.setState({ draft: { id: 'd1' } as never, status: 'ready' });
    expect(attach).toHaveBeenCalledWith(files);
  });
});
