/**
 * @file usePWA.test.ts
 * @vitest-environment jsdom
 * @description The worker's lifecycle in one tab: the first worker makes the page offline ready; a new version shows the pill; Reload lets it take over and reloads this tab only; a tab whose Reload was not pressed shows the pill when another tab's update takes over, and its own Reload then reloads at once; the app looks for a new version when it comes back to the screen (at most once in ten minutes) and every hour while visible.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

type Listener = () => void;

// Each test loads the module afresh (its state is the tab's), and an earlier test's module still listens on the document: each worker gets its own `update`, and the tests look at the newest.
const fake = vi.hoisted(() => ({
  listeners: new Map<string, () => void>(),
  update: vi.fn(async () => undefined),
  register: vi.fn(async () => undefined),
}));

vi.mock('workbox-window', () => ({
  Workbox: class {
    addEventListener(type: string, listener: Listener) {
      fake.listeners.set(type, listener);
    }
    register = fake.register;
    update = vi.fn(async () => undefined);
    constructor() {
      fake.update = this.update;
    }
  },
}));

const reload = vi.fn();
const postMessage = vi.fn();
let waiting: { postMessage: typeof postMessage } | null = null;
let controller: object | null = null;

function fire(type: string): void {
  fake.listeners.get(type)?.();
}

async function load() {
  vi.resetModules();
  return import('./usePWA');
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setInterval', 'setTimeout', 'Date'] });
  fake.listeners.clear();
  reload.mockClear();
  postMessage.mockClear();
  waiting = null;
  controller = {};
  Object.defineProperty(navigator, 'serviceWorker', {
    configurable: true,
    value: {
      get controller() {
        return controller;
      },
      getRegistration: async () => ({ waiting }),
    },
  });
  Object.defineProperty(window, 'location', { configurable: true, value: { ...window.location, reload } });
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' });
});

afterEach(() => vi.useRealTimers());

describe('a new version', () => {
  it('makes a page without a worker offline ready when the first worker takes over, without reloading', async () => {
    controller = null;
    const pwa = await load();
    await pwa.startPWA();
    fire('controlling');
    expect(reload).not.toHaveBeenCalled();
  });

  it('reloads the tab whose Reload was pressed once the new worker has taken over', async () => {
    const pwa = await load();
    await pwa.startPWA();
    fire('waiting');
    waiting = { postMessage };
    await pwa.applyUpdate();
    expect(postMessage).toHaveBeenCalledWith({ type: 'SKIP_WAITING' });
    expect(reload).not.toHaveBeenCalled();
    fire('controlling');
    expect(reload).toHaveBeenCalledOnce();
  });

  it('does not reload another open tab: it keeps its page and offers Reload, which then reloads at once', async () => {
    const other = await load();
    await other.startPWA();
    // Another tab pressed Reload: the new worker takes over here too.
    fire('controlling');
    expect(reload).not.toHaveBeenCalled();
    // Nothing waits any more; this tab's own Reload reloads it.
    waiting = null;
    await other.applyUpdate();
    expect(reload).toHaveBeenCalledOnce();
    expect(postMessage).not.toHaveBeenCalled();
  });
});

describe('looking for a new version', () => {
  it('looks when the app comes back to the screen, at most once in ten minutes', async () => {
    const pwa = await load();
    await pwa.startPWA();
    document.dispatchEvent(new Event('visibilitychange'));
    // Registering has just looked.
    expect(fake.update).not.toHaveBeenCalled();
    vi.setSystemTime(Date.now() + 11 * 60_000);
    document.dispatchEvent(new Event('visibilitychange'));
    expect(fake.update).toHaveBeenCalledOnce();
    document.dispatchEvent(new Event('visibilitychange'));
    expect(fake.update).toHaveBeenCalledOnce();
  });

  it('does not look while the page is hidden, and looks every hour while it is visible', async () => {
    const pwa = await load();
    await pwa.startPWA();
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'hidden' });
    vi.advanceTimersByTime(60 * 60_000);
    expect(fake.update).not.toHaveBeenCalled();
    Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' });
    vi.advanceTimersByTime(60 * 60_000);
    expect(fake.update).toHaveBeenCalledOnce();
  });
});
