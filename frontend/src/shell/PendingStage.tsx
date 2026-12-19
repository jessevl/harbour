/**
 * @file PendingStage.tsx
 * @description What the stage shows when a route's chunk or loader is slow (the router waits 150 ms first): the frame, with placeholder rows where the page will be, so a slow chunk never leaves the previous screen looking stuck.
 * Used by: router.ts as the default pending component.
 */
import { PlaceholderRows } from '@/ui/PlaceholderRows';

export function PendingStage() {
  return (
    <div className="h-full min-h-0" data-testid="stage-pending">
      <PlaceholderRows delay={0} label="Opening" />
    </div>
  );
}
