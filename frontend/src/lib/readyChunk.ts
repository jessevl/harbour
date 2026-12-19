/**
 * @file readyChunk.ts
 * @description A part loaded from its own chunk that renders without suspending once the chunk is in. A plain `lazy` component suspends on its first render even when its module has been fetched, and React holds a revealed boundary back for up to 300 ms after a fallback (the first Ctrl+K and the first new mail waited that long); this one draws the loaded component at once, and `preload` fetches the chunk when the browser is idle after the first paint, so opening a section, the palette or the compose window never waits for its code. A part first drawn while its chunk was still loading stays the lazy component, so it is never remounted (and never loses what it holds) when the chunk arrives.
 * Used by: the section pane, the command palette and the compose window (their chunks are preloaded by shell/useIdlePreload).
 */
import { createElement, lazy, type ComponentType } from 'react';

interface ReadyChunk<P extends object> {
  Component: ComponentType<P>;
  preload: () => Promise<void>;
}

/** A part loaded from its own chunk. `load` resolves to the component; the bundler fetches a chunk once, however often it is asked. */
export function readyChunk<P extends object>(load: () => Promise<ComponentType<P>>): ReadyChunk<P> {
  let loaded: ComponentType<P> | null = null;
  let drawnLazy = false;
  const fetchChunk = () =>
    load().then((component) => {
      loaded = component;
      return component;
    });
  const Lazy = lazy(() => fetchChunk().then((component) => ({ default: component })));
  function Component(props: P) {
    if (loaded && !drawnLazy) return createElement(loaded, props);
    drawnLazy = true;
    return createElement(Lazy, props);
  }
  return {
    Component,
    preload: () =>
      fetchChunk().then(
        () => undefined,
        () => undefined,
      ),
  };
}
