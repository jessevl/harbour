/**
 * @file main.tsx
 * @description Browser entry: styles, Harbour's line icons, then the TanStack Router tree. The root route decides between setup, sign-in and the app (shell/RootLayout.tsx).
 */
import './lib/setupLink'; // reads the setup link's fragment before the router rewrites the address
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { RouterProvider } from '@tanstack/react-router';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { HarbourChromeIcons } from '@/ui/icons';
import { createAppRouter } from './router';
import './index.css';

// The rail, the panes and the tab bar draw these icons, so they are registered before the first render.
registerHarbourIcons();

const router = createAppRouter();

const rootElement = document.getElementById('root');
if (!rootElement) throw new Error('Missing #root element');

createRoot(rootElement).render(
  <StrictMode>
    <HarbourChromeIcons>
      <RouterProvider router={router} />
    </HarbourChromeIcons>
  </StrictMode>,
);
