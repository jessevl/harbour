/**
 * @file helperTypes.ts
 * @description The shape of the e-mailed answer link of docs/api/care.md: the question a contact reads without signing in.
 * Used by: helperApi and the answer page.
 */

/** The question behind an answer link, read without signing in. */
export interface AnswerQuestion {
  text: string;
  from: string;
  state: 'asked' | 'yes' | 'no' | 'withdrawn';
  answers: Array<'yes' | 'no'>;
}
