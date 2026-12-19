/**
 * @file AfterIdle.tsx
 * @description Mounts its children once the browser is idle rather than in the commit that placed them. A clay canvas reads its box's size as it mounts, which forces the browser to lay out the page in the middle of that commit (about 50 ms on a phone with the thread list on screen), so a picture that appears while a person opens a thread would hold up the thread. The picture's box is there at once, so nothing moves when the picture arrives a moment later.
 * Used by: SectionPicture.
 */
import { useEffect, useState, type ReactNode } from 'react';
import { whenIdle } from '@/lib/whenIdle';

export function AfterIdle({ children }: { children: ReactNode }): ReactNode {
  const [ready, setReady] = useState(false);
  useEffect(() => whenIdle(() => setReady(true), 250), []);
  return ready ? children : null;
}
