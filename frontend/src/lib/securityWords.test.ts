/**
 * @file securityWords.test.ts
 * @description The words of Settings › Security and Backups: a browser's name from its User-Agent, the line under it (this browser is "Here now"), a device's platform and last use, and a backup's kind, date and size.
 */
import { describe, expect, it } from 'vitest';
import type { BrowserSession } from '@/api/sessionsApi';
import { backupLine, deviceUseLine, platformLabel, sessionLine, sessionTitle } from './securityWords';

const now = new Date(2026, 10, 12, 15, 0);
const firefox = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 14.5; rv:132.0) Gecko/20100101 Firefox/132.0';
const iphone = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1';

function session(over: Partial<BrowserSession> = {}): BrowserSession {
  return { id: 's1', userAgent: firefox, ip: '192.0.2.1', signedInAt: new Date(2026, 10, 3, 9, 30).toISOString(), lastSeenAt: new Date(2026, 10, 12, 10, 2).toISOString(), current: false, ...over };
}

describe('a signed-in browser', () => {
  it('is named by its system and browser', () => {
    expect(sessionTitle(session())).toBe('Mac · Firefox');
    expect(sessionTitle(session({ userAgent: iphone }))).toBe('iPhone · Safari');
    expect(sessionTitle(session({ userAgent: '' }))).toBe('Unknown browser');
  });

  it('says when it signed in, when it was last seen and from where', () => {
    expect(sessionLine(session(), now)).toBe('Signed in 3 Nov 09:30 · Last seen Today 10:02 · 192.0.2.1');
    expect(sessionLine(session({ current: true, ip: '' }), now)).toBe('Signed in 3 Nov 09:30 · Here now');
  });
});

describe('a device password', () => {
  it('names its platform and its last use', () => {
    expect(platformLabel('android')).toBe('Android (DAVx⁵)');
    expect(platformLabel('ios')).toBe('iPhone or iPad');
    expect(platformLabel('toaster')).toBe('toaster');
    expect(deviceUseLine('', now)).toBe('Not used yet');
    expect(deviceUseLine(new Date(2026, 10, 11, 8, 5).toISOString().replace('T', ' '), now)).toBe('Last used Yesterday 08:05');
  });
});

describe('a backup', () => {
  it('says whether it is nightly, when it was made and how large it is', () => {
    const modified = new Date(2026, 10, 12, 2, 15).toISOString();
    expect(backupLine({ key: '@auto_pb_backup_harbour_1.zip', size: 5 * 1024 * 1024, modified, auto: true }, now)).toBe('Nightly · Today 02:15 · 5.0 MB');
    expect(backupLine({ key: 'harbour_1.zip', size: 2048, modified, auto: false }, now)).toBe('Made by hand · Today 02:15 · 2 KB');
  });
});
