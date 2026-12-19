/**
 * @file mail.compose.$draftId.tsx
 * @description The `/mail/compose/$draftId` route: writing a mail, a draft the server holds. Undo after Send, a reply, a forward and the care sick sheet's prepared mail all open here.
 */
import { createFileRoute } from '@tanstack/react-router';
import { ComposeRoute } from '@/features/mail/ComposeView';

export const Route = createFileRoute('/mail/compose/$draftId')({ component: ComposeRoute });
