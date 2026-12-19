/**
 * @file forgotAttachment.ts
 * @description "Did you forget the attachment?": whether the words a person wrote in a mail (not the quoted original, not a forwarded message, not the signature) say a file comes with it, in English or Dutch ("attached", "see the attachment", "enclosed", "bijlage", "bijgevoegd", "als bijlage", "bijgesloten"). Send asks "Send without an attachment?" when they do and nothing is attached. Read from the plain text of the body (richOut's: quotes as "> " lines, the signature below "-- ").
 * Used by: the compose body's Send.
 */

/** The words that say a file comes with the mail; whole words only, so "attack" or "bijlagenummer" do not count. */
const MENTION = /(?<![\p{L}\p{N}])(attach(?:ed|es|ing|ment|ments)?|enclos(?:ed|ure|ures)|bijlage(?:n)?|bijgevoegd(?:e)?|bijgesloten|bijgaand(?:e)?|meegestuurd)(?![\p{L}\p{N}])/iu;

/** "On Mon 9 Nov 2026 07:02, Wil wrote:" and "Op 09-11-2026 07:02 schreef Wil:", the line above a quoted original. */
const QUOTE_LEAD = /^(on .{3,200} wrote:|op .{3,200} (schreef|heeft .{0,100} geschreven).*:)\s*$/i;

/** Where a forwarded original starts; what follows is someone else's mail. */
const FORWARD = /^-{3,}\s*(forwarded message|doorgestuurd bericht|original message|oorspronkelijk bericht)\s*-{3,}\s*$/i;

/** The part of a mail's plain text the person wrote: up to the signature or a forwarded original, without quoted lines and the line that leads into them. */
export function ownWords(text: string): string {
  const out: string[] = [];
  for (const line of text.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (line === '-- ' || line === '--' || FORWARD.test(trimmed)) break;
    if (trimmed.startsWith('>') || QUOTE_LEAD.test(trimmed)) continue;
    out.push(line);
  }
  return out.join('\n');
}

/** The word in the person's own text that says a file comes with it ("attached"), or "" when there is none. */
export function attachmentMention(text: string): string {
  return MENTION.exec(ownWords(text))?.[1] ?? '';
}

/** What Send asks, or null to send at once: the text mentions a file and nothing is attached or on its way. */
export function forgotAttachment(text: string, files: number): string | null {
  if (files > 0) return null;
  const word = attachmentMention(text);
  return word ? `Your mail says “${word}”, but nothing is attached.` : null;
}
