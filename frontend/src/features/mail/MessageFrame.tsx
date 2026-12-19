/**
 * @file MessageFrame.tsx
 * @description The body of a mail as the server made it: a whole sanitized document in an `<iframe srcdoc>` with `sandbox="allow-scripts allow-popups allow-popups-to-escape-sandbox"` (never the page's origin), under the server's Content-Security-Policy, which lets exactly one script run: the server's measure script. The frame cannot be measured from outside, so the script posts the page's real height after load and whenever it changes (a picture arriving, a new width) and the frame is exactly that tall: nothing is clipped and nothing scrolls inside it. Until the first report it stands at the server's estimate. A mail wider than the frame (a newsletter's 600 px table on a phone) is scaled down by the script until it fits, to half size at most; past that the script posts the width the mail needs, the frame takes it and its box scrolls sideways, so nothing is cut off. On a phone the box runs to the edges of what holds it (`--frame-bleed`, that container's own side padding), for the width. Plain text with nothing folded is shown by the reader itself in Literata, not here.
 * Used by: the message body.
 */
import { useEffect, useRef, useState } from 'react';
import { readMeasure } from './messageMeasure';

const MIN = 120;

/** What the script last said about one document: its height, and the width it needs past the frame's (0 when it fits). */
interface Measured {
  html: string;
  px: number;
  width: number;
}

export function MessageFrame({ html, height, title }: { html: string; height: number; title: string }) {
  const ref = useRef<HTMLIFrameElement>(null);
  const [measured, setMeasured] = useState<Measured | null>(null);

  useEffect(() => {
    const onMessage = (e: MessageEvent) => {
      if (e.source !== ref.current?.contentWindow) return;
      const read = readMeasure(e.data);
      if (read) setMeasured({ html, ...read });
    };
    window.addEventListener('message', onMessage);
    return () => window.removeEventListener('message', onMessage);
  }, [html]);

  const current = measured && measured.html === html ? measured : null;
  const shown = current ? current.px : Math.max(MIN, Math.round(height));
  const wide = current?.width ?? 0;
  return (
    <div
      data-testid="message-frame-box"
      className="overflow-x-auto overscroll-x-contain rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] max-sm:mx-[calc(var(--frame-bleed,0px)*-1)] max-sm:rounded-none max-sm:border-x-0"
    >
      <iframe
        ref={ref}
        title={title}
        data-testid="message-frame"
        sandbox="allow-scripts allow-popups allow-popups-to-escape-sandbox"
        srcDoc={html}
        scrolling="no"
        // 1 px wide with a minimum of the box (or of what the mail needs): Safari on iOS otherwise grows a frame to its page's width.
        style={{ height: shown, width: 1, minWidth: wide > 0 ? `max(100%, ${wide}px)` : '100%' }}
        className="block bg-[var(--paper)]"
      />
    </div>
  );
}
