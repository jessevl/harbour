/**
 * @file vitest.setup.ts
 * @description Global Vitest setup: jest-dom matchers and an in-memory IndexedDB for every test; for tests in jsdom also DOM cleanup and stubs for browser APIs jsdom lacks.
 */
import '@testing-library/jest-dom/vitest';
import 'fake-indexeddb/auto';
import { afterEach, vi } from 'vitest';

// Tests of plain modules run in Node (see vitest.config.ts): no window to stub, and no need to load React Testing Library.
if (typeof window !== 'undefined') {
  const { cleanup, configure } = await import('@testing-library/react');
  // The shell's screens load lazily; with every worker busy the first import can pass the default 1 s of findBy.
  configure({ asyncUtilTimeout: 3000 });
  afterEach(() => {
    cleanup();
  });

  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  });

  class ObserverStub {
    observe = vi.fn();
    unobserve = vi.fn();
    disconnect = vi.fn();
    takeRecords = vi.fn(() => []);
  }
  globalThis.ResizeObserver = ObserverStub as unknown as typeof ResizeObserver;
  globalThis.IntersectionObserver = ObserverStub as unknown as typeof IntersectionObserver;

  window.scrollTo = vi.fn();
}
