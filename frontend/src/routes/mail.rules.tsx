/**
 * @file mail.rules.tsx
 * @description The `/mail/rules` route: Rules, the built-in ones among the person's own.
 */
import { createFileRoute } from '@tanstack/react-router';
import { RulesPage } from '@/features/mail/RulesPage';

export const Route = createFileRoute('/mail/rules')({ component: RulesPage });
