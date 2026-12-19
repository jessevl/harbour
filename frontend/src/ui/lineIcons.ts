/**
 * @file lineIcons.ts
 * @description The line drawings of Harbour's menu verbs that Frameer's line set and harbourIcons.ts do not have: Snooze, Reply all, Mark as read and unread, Spam, New folder, Hide, Write, the calendar's (Print is Frameer's), Day, Week, Month and Lanes (Agenda is Frameer's), and the video call of an event's Join. Menus reuse the names that exist already (reply, forward, archive, car, copy, swap, sick, people, pin, bell for reminders, phone for Call, trash, open, calendar and the rest; Frameer refuses a name it draws); this file is only for what is missing. One entry per verb.
 * Same recipe as harbourIcons.ts: layered shapes through the line kit, with the moving parts named (`lt`, `day`, `plc`, `hands`).
 * Used by: harbourIcons.ts (it registers them with Frameer), and through it every menu builder.
 */
import { rr } from '../../frameer/src/icons/glass.ts';
import type { LineDef } from '../../frameer/src/icons/line.ts';
import { circle, dot } from '../icons/sectionDrawings';

export const LINE_ICONS = {
  snooze: {
    name: 'Snooze',
    draw: (h) => h.g(circle(12, 13.4, 7.8)) + h.i('M12 9.4v4.4l2.8 1.7', 1.7, 'hands') + h.i('M3.6 6.2 6.8 3.4M20.4 6.2 17.2 3.4', 1.7, 'lt'),
  },
  replyall: {
    name: 'Reply all',
    draw: (h) => h.g('M9 5.5 3 11l6 5.5V13c4.4 0 7.4 1.3 9.5 4.6-.5-5.2-3.6-8.9-9.5-9.1Z') + h.i('M14 5.2 11.4 7.6M20.6 17.6c-.2-3-1.6-5.4-3.8-7', 1.6, 'lt'),
  },
  markread: {
    name: 'Mark as read',
    draw: (h) => h.g('M3 10.4 12 4l9 6.4v8.1a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 18.5Z') + h.i('M8.4 13.6l2.6 2.6 4.8-5', 1.8, 'lt'),
  },
  markunread: {
    name: 'Mark as unread',
    draw: (h) => h.g(rr(3, 5.5, 18, 14, 3)) + h.i('M3.8 8.2 12 13.6l8.2-5.4', 1.6) + dot(19, 5.6, 2.6, 'day'),
  },
  spam: {
    name: 'Spam',
    draw: (h) => h.g('M8.4 3h7.2L21 8.4v7.2L15.6 21H8.4L3 15.6V8.4Z') + h.i('M12 7.6v5.2', 1.8, 'lt') + dot(12, 16.2, 1.2),
  },
  newfolder: {
    name: 'New folder',
    draw: (h) => h.g('M3 18V6a1.5 1.5 0 0 1 1.5-1.5h4l2 2h9A1.5 1.5 0 0 1 21 8v10a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18Z') + h.i('M12 10.2v6M9 13.2h6', 1.7, 'plc'),
  },
  hide: {
    name: 'Hide',
    draw: (h) => h.g('M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12Z') + h.i('M4.5 20 19.5 4', 1.8, 'lt'),
  },
  write: {
    name: 'Write',
    draw: (h) => h.g(rr(3.5, 4.5, 17, 15, 3.4)) + h.i('M8 10h8M8 14h4.6', 1.7, 'lt'),
  },
  day: {
    name: 'Day',
    draw: (h) => h.g(rr(3, 4.5, 18, 16.5, 3.2)) + h.i('M3 9.5h18', 1.6) + h.i('M8 2.6v3.4M16 2.6v3.4', 1.7, 'lt') + dot(12, 15, 2.4, 'day'),
  },
  week: {
    name: 'Week',
    draw: (h) => h.g(rr(3, 4.5, 18, 16.5, 3.2)) + h.i('M3 9.5h18', 1.6) + h.i('M8 2.6v3.4M16 2.6v3.4', 1.7, 'lt') + h.i('M9 9.5V21M15 9.5V21', 1.3) + dot(12, 15, 1.4, 'day'),
  },
  threeday: {
    name: '3 days',
    draw: (h) => h.g(rr(3, 4.5, 18, 16.5, 3.2)) + h.i('M3 9.5h18', 1.6) + h.i('M8 2.6v3.4M16 2.6v3.4', 1.7, 'lt') + h.i('M9 9.5V21M15 9.5V21', 1.3) + h.i('M5.6 13.4h1.8M10.6 13.4h2.8M16.6 13.4h1.8M10.6 16.6h2.8', 1.5, 'day'),
  },
  month: {
    name: 'Month',
    draw: (h) => h.g(rr(3, 4.5, 18, 16.5, 3.2)) + h.i('M3 9.5h18', 1.6) + h.i('M8 2.6v3.4M16 2.6v3.4', 1.7, 'lt') + dot(7.6, 13, 1.1) + dot(12, 13, 1.1) + dot(16.4, 13, 1.1) + dot(7.6, 17, 1.1) + dot(12, 17, 1.1) + dot(16.4, 17, 1.6, 'day'),
  },
  lanes: {
    name: 'Lanes',
    draw: (h) => h.g(rr(3, 3.5, 11, 4.6, 1.6)) + h.g(rr(8, 9.7, 13, 4.6, 1.6), 'lt') + h.g(rr(3, 15.9, 8, 4.6, 1.6)) + h.i('M15.5 18.2h5', 1.7, 'day'),
  },
  videocall: {
    name: 'Video call',
    draw: (h) => h.g(rr(2.5, 6.5, 13, 11, 2.8)) + h.i('M15.5 10.6 21 7.6v8.8l-5.5-3', 1.7, 'lt'),
  },
} satisfies Record<string, LineDef>;

declare module '@frameer/icons/line' {
  // eslint-disable-next-line @typescript-eslint/no-empty-object-type
  interface ExtraLineNames extends Record<keyof typeof LINE_ICONS, true> {}
}
