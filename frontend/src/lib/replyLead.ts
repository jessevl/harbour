/**
 * @file replyLead.ts
 * @description Puts a short reply (a quick reply chip) at the top of a reply draft's body (a new one, or one in progress), above the empty line and the quoted original the server wrote: as its own paragraph in the HTML (escaped) and as the first line of the text.
 * Used by: stores/composeStore (start with a lead, addLead).
 */

function escapeHtml(text: string): string {
  return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

/** The body with `lead` first; an empty lead leaves it as it is. */
export function withLead(body: { text: string; html: string }, lead: string): { text: string; html: string } {
  const line = lead.trim();
  if (line === '') return body;
  return { text: `${line}\n${body.text}`, html: `<p>${escapeHtml(line)}</p>${body.html}` };
}
