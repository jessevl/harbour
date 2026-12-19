/**
 * @file hlc.ts
 * @description The hybrid logical clock that stamps every queued write, so the order of changes made on one device survives clock jumps and restarts (hlcState persists it). The clock is Frameer's (`@frameer/lib/hlc`); Harbour keeps its node id under `harbour_node_id`. Harbour merges on the server, per property, so no field timestamps are kept.
 * Used by: hlcState and the operations.
 */
import { deviceClock } from '@frameer/lib/hlc';

export { serializeHLC } from '@frameer/lib/hlc';

const clock = deviceClock('harbour_node_id');

/** The device's clock. */
export const getHLC = clock.get;
