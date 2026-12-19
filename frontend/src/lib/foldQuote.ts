/**
 * @file foldQuote.ts
 * @description Where a reply's own words end and the quoted original begins, so a phone can fold the quote ("Show quoted text") and a tap in the reply cannot land inside it. The server writes a reply as the cursor line, the signature, then a blank line, the "On … wrote:" line and the quote in a blockquote; the quote starts at that blank line.
 * Used by: ComposeBody (the phone's reply).
 */

/** The reply's HTML in two: what the person writes in, and the quote that stays folded. Null when the body has no quote. */
export function splitQuote(html: string): { head: string; quote: string } | null {
  const block = html.indexOf('<blockquote>');
  if (block < 0) return null;
  const at = html.lastIndexOf('<p><br></p><p>', block);
  if (at < 0) return null;
  return { head: html.slice(0, at), quote: html.slice(at) };
}
