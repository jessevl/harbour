/**
 * @file suite.callback.tsx
 * @description The `/suite/callback` route: where Yard returns the browser after "Continue with Yard". Public: it works without a session.
 */
import { createFileRoute } from '@tanstack/react-router';
import { YardCallbackPage } from '@/features/auth/YardCallbackPage';

export const Route = createFileRoute('/suite/callback')({
  component: YardCallbackPage,
});
