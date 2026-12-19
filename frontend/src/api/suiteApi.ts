/**
 * @file suiteApi.ts
 * @description The suite routes the browser uses: `GET /api/suite/apps` (the other suite apps Yard installed beside Harbour, for the rail's app switcher; signed-in people only; empty when the server was not told about any), `GET /api/suite/info` (public: whether Yard manages this Harbour and where it is) and `POST /api/suite/signin` (Yard's id token for Harbour's own session). Contract: docs/api/suite-accounts.md.
 * Used by: the rail (HarbourRail), the sign-in page, the callback page, Settings.
 */
import { pb } from './client';
import { isRecord } from './parse';
import { saveAuthResponse } from './setupApi';

export function loadSuiteApps(): Promise<unknown> {
  return pb.send('/api/suite/apps', { method: 'GET' });
}

/** What the server says about Yard: managed or standalone, and Yard's address for the browser. */
export interface SuiteInfo {
  managed: boolean;
  yardUrl: string;
  clientId: string;
  /** True when the browser reached Harbour on a public name; `yardUrl` is then Yard's public sign-in address. */
  public: boolean;
}

export const STANDALONE: SuiteInfo = { managed: false, yardUrl: '', clientId: 'harbour', public: false };

export async function fetchSuiteInfo(): Promise<SuiteInfo> {
  const data: unknown = await pb.send('/api/suite/info', { method: 'GET' });
  if (!isRecord(data) || data.managed !== true) return STANDALONE;
  const yardUrl = typeof data.yardUrl === 'string' ? data.yardUrl : '';
  const clientId = typeof data.clientId === 'string' ? data.clientId : 'harbour';
  return yardUrl ? { managed: true, yardUrl, clientId, public: data.public === true } : STANDALONE;
}

/** Posts Yard's id token and stores the session answer (`token` and `record`) as password sign-in does. */
export async function postYardSignIn(idToken: string, nonce: string): Promise<void> {
  saveAuthResponse(await pb.send('/api/suite/signin', { method: 'POST', body: { idToken, nonce } }));
}
