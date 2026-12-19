/**
 * @file pushSupport.ts
 * @description What this browser can do about push, as a pure function of what it reports: supported, denied (the person said no in the browser), needs-install (iOS only delivers push to an installed web app), or unsupported; the label a device is stored under ("iPhone · Safari"); and the VAPID key as the bytes `pushManager.subscribe` wants.
 * Used by: stores/pushStore.ts and features/settings/NotificationsSettings.tsx.
 */

export type PushSupport = 'supported' | 'denied' | 'needs-install' | 'unsupported';

export interface PushEnv {
  hasServiceWorker: boolean;
  hasPushManager: boolean;
  hasNotification: boolean;
  permission: NotificationPermission | 'unsupported';
  userAgent: string;
  /** Running as an installed web app (display-mode standalone, or iOS's `navigator.standalone`). */
  standalone: boolean;
}

export function isIOS(userAgent: string): boolean {
  return /iPad|iPhone|iPod/.test(userAgent) || (/Macintosh/.test(userAgent) && /Mobile/.test(userAgent));
}

/** Whether this device can be turned on now, and if not, why. */
export function pushSupport(env: PushEnv): PushSupport {
  // iOS Safari only has the push API inside an installed web app, so a tab there says "install first".
  if (isIOS(env.userAgent) && !env.standalone) return 'needs-install';
  if (!env.hasServiceWorker || !env.hasPushManager || !env.hasNotification || env.permission === 'unsupported') return 'unsupported';
  if (env.permission === 'denied') return 'denied';
  return 'supported';
}

/** Reads the environment from a window (the caller passes `window`). */
export function readPushEnv(win: Window & typeof globalThis): PushEnv {
  const hasNotification = typeof win.Notification !== 'undefined';
  const nav = win.navigator;
  return {
    hasServiceWorker: 'serviceWorker' in nav,
    hasPushManager: 'PushManager' in win,
    hasNotification,
    permission: hasNotification ? win.Notification.permission : 'unsupported',
    userAgent: nav.userAgent,
    standalone: win.matchMedia('(display-mode: standalone)').matches || ('standalone' in nav && nav.standalone === true),
  };
}

/** A name for this device such as "iPhone · Safari" or "Windows · Chrome". */
export function deviceLabel(userAgent: string): string {
  let device = 'Device';
  if (/iPhone/.test(userAgent)) device = 'iPhone';
  else if (/iPad/.test(userAgent)) device = 'iPad';
  else if (/Android/.test(userAgent)) device = 'Android';
  else if (/Windows/.test(userAgent)) device = 'Windows';
  else if (/Macintosh|Mac OS X/.test(userAgent)) device = 'Mac';
  else if (/Linux|X11/.test(userAgent)) device = 'Linux';
  let browser = 'browser';
  if (/Edg\//.test(userAgent)) browser = 'Edge';
  else if (/Firefox|FxiOS/.test(userAgent)) browser = 'Firefox';
  else if (/Chrome|CriOS/.test(userAgent)) browser = 'Chrome';
  else if (/Safari/.test(userAgent)) browser = 'Safari';
  return `${device} · ${browser}`;
}

/** The VAPID public key (base64url) as the bytes `applicationServerKey` takes. */
export function keyBytes(base64url: string): Uint8Array<ArrayBuffer> {
  const pad = '='.repeat((4 - (base64url.length % 4)) % 4);
  const raw = atob((base64url + pad).replace(/-/g, '+').replace(/_/g, '/'));
  const out = new Uint8Array(new ArrayBuffer(raw.length));
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

/** The accounts a device is narrowed to after one is switched on or off; an empty list means every account, so switching all on returns to it. */
export function toggleAccount(selected: readonly string[], all: readonly string[], id: string, on: boolean): string[] {
  const current = selected.length === 0 ? [...all] : selected.filter((a) => all.includes(a));
  const next = on ? [...new Set([...current, id])] : current.filter((a) => a !== id);
  return all.every((a) => next.includes(a)) ? [] : next;
}
