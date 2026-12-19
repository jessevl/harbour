/**
 * @file mail.compose.index.tsx
 * @description The `/mail/compose?to=<mailto URL>` route: the address the browser opens for a `mailto:` link once Harbour is its mail handler (lib/mailto). `subject`, `cc`, `bcc` and `body` may also come as their own parameters, for a link written by hand; the mailto URL's own fields win.
 */
import { createFileRoute } from '@tanstack/react-router';
import { MailtoCompose } from '@/features/mail/MailtoCompose';

/** The router reads a value that looks like JSON as JSON (an address of only digits arrives as a number). */
const text = (value: unknown): string => (typeof value === 'string' ? value : typeof value === 'number' ? String(value) : '');

export const Route = createFileRoute('/mail/compose/')({
  validateSearch: (search: Record<string, unknown>): { to: string } => {
    const extra = (['cc', 'bcc', 'subject', 'body'] as const).map((key) => [key, text(search[key])] as const).filter(([, value]) => value !== '');
    const to = text(search.to);
    if (extra.length === 0) return { to };
    // Hand-written parameters join the mailto URL as its own fields, after the ones it carries.
    const joined = extra.map(([key, value]) => `${key}=${encodeURIComponent(value)}`).join('&');
    return { to: `${to}${to.includes('?') ? '&' : '?'}${joined}` };
  },
  component: function MailtoRoute() {
    const { to } = Route.useSearch();
    return <MailtoCompose link={to} />;
  },
});
