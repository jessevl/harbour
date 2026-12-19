/**
 * @file mail.tsx
 * @description The `/mail` layout route: it loads the person's mail accounts and follows their realtime topics for the pane, the list and the open thread (features/mail/MailLayout). The router splits it into its own chunk.
 */
import { createFileRoute } from '@tanstack/react-router';
import { MailLayout } from '@/features/mail/MailLayout';

export const Route = createFileRoute('/mail')({ component: MailLayout });
