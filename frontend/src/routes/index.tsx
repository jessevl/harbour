/**
 * @file index.tsx
 * @description The `/` route: the app opens on the Calendar, on the desktop and on a phone.
 */
import { createFileRoute, redirect } from '@tanstack/react-router';

export const Route = createFileRoute('/')({
  beforeLoad: () => {
    throw redirect({ to: '/calendar', replace: true });
  },
});
