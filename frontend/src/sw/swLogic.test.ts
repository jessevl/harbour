/**
 * @file swLogic.test.ts
 * @description Tests the service worker's decisions: the paths it never touches, the precache route, the push payload turned into notification options, and where a click goes with and without an action.
 */
import { describe, expect, it } from 'vitest';
import { clickTarget, isDenied, notificationOptions, parsePush, routeFor } from './swLogic';

const ORIGIN = 'https://harbour.test';

describe('isDenied', () => {
  it('leaves the API, DAV, discovery and the admin to the network', () => {
    for (const path of ['/api/health', '/api', '/dav/calendars/x', '/.well-known/caldav', '/_/']) {
      expect(isDenied(path), path).toBe(true);
    }
  });

  it('leaves the worker and the manifest alone, so they are always fresh', () => {
    expect(isDenied('/sw.js')).toBe(true);
    expect(isDenied('/manifest.webmanifest')).toBe(true);
  });

  it('answers the app routes and files', () => {
    for (const path of ['/', '/calendar', '/mail/inbox/abc', '/assets/index-1.js', '/icons/icon-192.png', '/settings/notifications', '/apiary']) {
      expect(isDenied(path), path).toBe(false);
    }
  });
});

describe('routeFor', () => {
  it('answers a navigation with the shell and a file from the precache', () => {
    expect(routeFor('/calendar', 'navigate', true)).toBe('shell');
    expect(routeFor('/assets/index-1.js', 'no-cors', true)).toBe('static');
  });

  it('never routes a denied path, navigation or not', () => {
    expect(routeFor('/_/', 'navigate', true)).toBe('ignore');
    expect(routeFor('/api/home', 'cors', true)).toBe('ignore');
    expect(routeFor('/dav/', 'cors', false)).toBe('ignore');
  });

  it('keeps what was loaded when nothing is precached (development)', () => {
    expect(routeFor('/src/main.tsx', 'cors', false)).toBe('dev');
  });
});

describe('parsePush', () => {
  it('reads the contract', () => {
    const payload = parsePush(
      JSON.stringify({ title: 'Can you take Nina on Friday?', body: 'Mila asks', url: '/care/today?ask=1', tag: 'ask-1', kind: 'ask', actions: [{ action: 'yes', title: 'Yes', url: '/answer/x?yes' }, { action: 'no', title: 'I cannot', url: '/answer/x?no' }] }),
    );
    expect(payload).toMatchObject({ title: 'Can you take Nina on Friday?', body: 'Mila asks', url: '/care/today?ask=1', tag: 'ask-1', kind: 'ask' });
    expect(payload.actions).toHaveLength(2);
  });

  it('still shows something for a message it cannot read', () => {
    for (const raw of [null, '', 'not json', '[]', '"text"', '{}']) {
      const payload = parsePush(raw);
      expect(payload.title, String(raw)).toBe('Harbour');
      expect(payload.url).toBe('/');
      expect(payload.actions).toEqual([]);
    }
  });

  it('drops an unknown kind, an incomplete action and actions past three', () => {
    const payload = parsePush(JSON.stringify({ title: 'x', kind: 'weather', actions: [{ action: 'a' }, { action: 'b', title: 'B' }, { action: 'c', title: 'C' }, { action: 'd', title: 'D' }, { action: 'e', title: 'E' }] }));
    expect(payload.kind).toBe('');
    // Only the first three entries are read; the first of those has no title.
    expect(payload.actions.map((a) => a.action)).toEqual(['b', 'c']);
  });
});

describe('notificationOptions', () => {
  it('turns a payload into showNotification options', () => {
    const options = notificationOptions(parsePush(JSON.stringify({ title: 'Hi', body: '3 new mails in Home', url: '/mail/inbox/t1', tag: 'mail-home', kind: 'mail', actions: [{ action: 'open', title: 'Open', url: '/mail/inbox/t1' }] })), '/icons/icon-192.png');
    expect(options).toMatchObject({ body: '3 new mails in Home', tag: 'mail-home', icon: '/icons/icon-192.png', actions: [{ action: 'open', title: 'Open' }] });
    expect(options.data).toMatchObject({ url: '/mail/inbox/t1', kind: 'mail' });
  });

  it('leaves out the tag and the actions when there are none', () => {
    const options = notificationOptions(parsePush(JSON.stringify({ title: 'Hi', url: '/' })), '/i.png');
    expect(options).not.toHaveProperty('tag');
    expect(options).not.toHaveProperty('actions');
  });
});

describe('clickTarget', () => {
  const data = { url: '/mail/inbox/t1', actions: [{ action: 'yes', title: 'Yes', url: '/answer/x?yes' }] };

  it('opens the notification address on a plain click', () => {
    expect(clickTarget(data, '', ORIGIN)).toBe('/mail/inbox/t1');
  });

  it('opens the chosen action address', () => {
    expect(clickTarget(data, 'yes', ORIGIN)).toBe('/answer/x?yes');
  });

  it('falls back to the notification address for an action it does not know', () => {
    expect(clickTarget(data, 'other', ORIGIN)).toBe('/mail/inbox/t1');
  });

  it('never leaves the origin, and opens the front page for nothing usable', () => {
    expect(clickTarget({ url: 'https://evil.test/x' }, '', ORIGIN)).toBe('/');
    expect(clickTarget(null, '', ORIGIN)).toBe('/');
    expect(clickTarget({ url: `${ORIGIN}/calendar?week=1#a` }, '', ORIGIN)).toBe('/calendar?week=1#a');
  });
});
