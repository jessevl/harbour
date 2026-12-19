/**
 * @file careQueue.ts
 * @description The care check-in as a queued write (`care.checkin`, `care.checkin.undo`): the legs and the moment the person pressed, so the server stamps the check-in with the time it happened and not the time it arrived. No screen queues one; the queue sender sends any that a device still holds, so the body's shape stays.
 * Used by: the queue sender (sync/dav/send.ts).
 */

/** What a queued check-in carries: the legs and the instant it happened (RFC 3339). Taking it back carries only the legs. */
export interface CareQueueBody {
  legs: string[];
  at?: string;
}
