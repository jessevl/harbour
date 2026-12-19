/**
 * @file __root.tsx
 * @description Root route: the layout lives in shell/RootLayout.tsx.
 */
import { createRootRoute } from '@tanstack/react-router';
import { RootLayout } from '@/shell/RootLayout';

export const Route = createRootRoute({ component: RootLayout });
