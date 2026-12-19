/**
 * @file pushSupport.test.ts
 * @description Tests of the push support states (supported, denied, iOS that needs installing, unsupported), the device label, the key bytes and narrowing by mail account.
 */
import { describe, expect, it } from 'vitest';
import { deviceLabel, keyBytes, pushSupport, toggleAccount, type PushEnv } from './pushSupport';

const CHROME = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36';
const IPHONE = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1';
const env = (over: Partial<PushEnv> = {}): PushEnv => ({ hasServiceWorker: true, hasPushManager: true, hasNotification: true, permission: 'default', userAgent: CHROME, standalone: false, ...over });

describe('pushSupport', () => {
  it('is supported where the browser has everything and has not said no', () => {
    expect(pushSupport(env())).toBe('supported');
    expect(pushSupport(env({ permission: 'granted' }))).toBe('supported');
  });
  it('is denied after the person blocked notifications', () => {
    expect(pushSupport(env({ permission: 'denied' }))).toBe('denied');
  });
  it('asks iOS in a tab to install first, and works once installed', () => {
    expect(pushSupport(env({ userAgent: IPHONE, hasPushManager: false }))).toBe('needs-install');
    expect(pushSupport(env({ userAgent: IPHONE, standalone: true }))).toBe('supported');
  });
  it('is unsupported without a worker, push manager or notifications', () => {
    expect(pushSupport(env({ hasServiceWorker: false }))).toBe('unsupported');
    expect(pushSupport(env({ hasPushManager: false }))).toBe('unsupported');
    expect(pushSupport(env({ hasNotification: false, permission: 'unsupported' }))).toBe('unsupported');
  });
});

describe('deviceLabel', () => {
  it('names the device and the browser', () => {
    expect(deviceLabel(IPHONE)).toBe('iPhone · Safari');
    expect(deviceLabel(CHROME)).toBe('Windows · Chrome');
    expect(deviceLabel('')).toBe('Device · browser');
  });
});

describe('keyBytes', () => {
  it('decodes base64url', () => {
    expect(Array.from(keyBytes('AQID'))).toEqual([1, 2, 3]);
    expect(Array.from(keyBytes('-_8'))).toEqual([251, 255]);
  });
});

describe('toggleAccount', () => {
  const all = ['a', 'b', 'c'];
  it('narrows from every account to the others', () => {
    expect(toggleAccount([], all, 'b', false)).toEqual(['a', 'c']);
  });
  it('returns to every account when the last one is switched on', () => {
    expect(toggleAccount(['a', 'c'], all, 'b', true)).toEqual([]);
  });
  it('drops accounts that no longer exist', () => {
    expect(toggleAccount(['a', 'gone'], all, 'b', true)).toEqual(['a', 'b']);
  });
});
