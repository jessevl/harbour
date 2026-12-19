/**
 * @file calendar_.deleted.tsx
 * @description The `/calendar/deleted` route: Recently deleted, a page of the calendar section beside the calendar (not inside its page), in its own chunk.
 */
import { createFileRoute } from '@tanstack/react-router';
import { RecentlyDeleted } from '@/features/calendar/RecentlyDeleted';

export const Route = createFileRoute('/calendar_/deleted')({ component: RecentlyDeleted });
