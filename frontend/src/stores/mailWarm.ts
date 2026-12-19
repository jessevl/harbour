/**
 * @file mailWarm.ts
 * @description The mail routes' loaders: they start the fetch of a box's or a folder's first page and of an open thread into mail's memory, without waiting for it, so a hover on a link (the router preloads on intent) or the navigation itself warms the screen before it renders. Loaders stay in the entry chunk, so this file only imports the mail store when it runs.
 * Used by: routes/mail.$box.tsx, mail.$box.$threadId.tsx, mail.folders.$folderId.tsx, mail.folders.$folderId.$threadId.tsx.
 */

/** What a mail route names: a box or a folder, and maybe a thread. */
export type MailTarget = { box: string; thread?: string } | { folder: string; thread?: string };

export function warmMail(target: MailTarget): void {
  void Promise.all([import('./mailStore'), import('@/lib/mailSelect')])
    .then(([{ useMailStore }, { boxView }]) => {
      const store = useMailStore.getState();
      store.prefetchView('folder' in target ? { kind: 'folder', folder: target.folder } : boxView(target.box));
      if (target.thread) store.prefetch(target.thread);
    })
    .catch(() => undefined); // a chunk that did not load is loaded again by the route itself
}
