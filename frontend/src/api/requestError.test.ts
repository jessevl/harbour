/**
 * @file requestError.test.ts
 * @description The words of a failed request: a refused field becomes the form's sentence (Harbour's `data.fields` and PocketBase's `data.<field>.message` alike), or "Check the highlighted field." / "Check what you entered." with the field named for marking; the server's text never shows, except the message of a conflict or a refusal (409, 412, 422), which Harbour writes for people; each status says what to do; no connection says so; the server's answer goes to the console.
 */
import { ClientResponseError } from 'pocketbase';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { failedFields, requestErrorMessage, requestFailure, statusFailureMessage } from './requestError';

describe('statusFailureMessage', () => {
  it('shows the server’s words only for 409, 412 and 422 and puts any other status in the app’s words', () => {
    expect(statusFailureMessage(422, 'Not taken', 'That time is taken.')).toBe('That time is taken.');
    expect(statusFailureMessage(403, 'Not taken', 'Forbidden: rule 7')).toBe('Not taken. You may not do this.');
    expect(statusFailureMessage(400, 'Not taken', 'raw field names')).toBe('Not taken.');
  });
});

const answer = (status: number, message: string, data: Record<string, unknown> = {}) => new ClientResponseError({ url: '/api/x', status, response: { status, message, data } });

let warn: ReturnType<typeof vi.spyOn>;
beforeEach(() => {
  warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined);
});
afterEach(() => {
  warn.mockRestore();
  vi.unstubAllGlobals();
});

describe('requestFailure', () => {
  it('turns a field the form knows into its sentence, never the server’s field name or text', () => {
    const error = answer(400, 'name at least one leg', { fields: { legs: 'name at least one leg' } });
    const failure = requestFailure(error, 'Could not send the question', { fields: { legs: 'Choose the drop-offs or pick-ups to ask for.' } });
    expect(failure).toEqual({ message: 'Choose the drop-offs or pick-ups to ask for.', field: 'legs' });
    expect(failure.message).not.toContain('legs');
    expect(warn).toHaveBeenCalled();
  });

  it('reads PocketBase’s field errors too', () => {
    const error = answer(400, 'Failed to create record.', { dish: { code: 'validation_length_out_of_range', message: 'Must be no more than 200 characters.' } });
    expect(requestFailure(error, 'Could not save', { fields: { dish: 'The dish is too long.' } })).toEqual({ message: 'The dish is too long.', field: 'dish' });
    expect(failedFields(error.response.data)).toEqual(['dish']);
  });

  it('asks to check the highlighted field when the form marks it, else what was entered', () => {
    const error = answer(400, 'Some fields are wrong.', { fields: { 'closed.days': 'each day needs a from and a to date, in order' } });
    expect(requestFailure(error, 'Could not save the place.', { marks: true })).toEqual({ message: 'Could not save the place. Check the highlighted field.', field: 'closed.days' });
    expect(requestErrorMessage(error, 'Could not save the place.')).toBe('Could not save the place. Check what you entered.');
  });

  it('says the fallback alone for a 400 without fields', () => {
    expect(requestErrorMessage(answer(400, 'Send {step, status?, choices?}.'), 'Harbour could not save that')).toBe('Harbour could not save that.');
  });

  it('shows the message of a conflict or a refusal, which Harbour writes for people', () => {
    expect(requestErrorMessage(answer(422, 'Apple did not accept this app-specific password.'), 'The sign-in did not work.')).toBe('Apple did not accept this app-specific password.');
    expect(requestErrorMessage(answer(409, 'This e-mail address belongs to someone else.'), 'Could not accept the invitation')).toBe('This e-mail address belongs to someone else.');
    expect(requestErrorMessage(answer(412, 'Someone changed this since you opened it.'), 'Could not save')).toBe('Someone changed this since you opened it.');
    expect(requestErrorMessage(answer(409, ''), 'Could not start the move')).toMatch(/^Could not start the move\. It changed elsewhere/);
  });

  it('says what to do for each status, without the server’s words', () => {
    expect(requestErrorMessage(answer(403, 'Your role may not do this.'), 'Could not end the link')).toBe('Could not end the link. You may not do this.');
    expect(requestErrorMessage(answer(404, 'Rule not found.'), 'Could not remove the care.')).toBe('Could not remove the care. It is no longer there; it may have been removed elsewhere.');
    expect(requestErrorMessage(answer(429, 'Too many requests.'), 'Sign-in failed.')).toBe('Sign-in failed. Too many tries. Wait a minute and try again.');
    expect(requestErrorMessage(answer(500, 'Something went wrong while processing your request.'), 'Could not save')).toBe('Could not save. Something went wrong on the server. Try again in a moment.');
  });

  it('says the connection when the server could not be reached', () => {
    const unreachable = new ClientResponseError({ url: '/api/x', status: 0, response: {} });
    expect(requestErrorMessage(unreachable, 'Could not save')).toBe('Could not save. Harbour could not be reached. Check the connection and try again.');
    vi.stubGlobal('navigator', { onLine: false });
    expect(requestErrorMessage(unreachable, 'Could not save')).toBe('Could not save. Needs a connection.');
    expect(requestErrorMessage(new Error('The care day answered in a shape this app does not know'), 'Could not read the day.')).toBe('Could not read the day. Needs a connection.');
  });

  it('keeps the app’s own errors to the console', () => {
    expect(requestErrorMessage(new Error('The care day answered in a shape this app does not know'), 'Could not read the day.')).toBe('Could not read the day.');
    expect(requestErrorMessage(new Error('Needs a connection'), 'Could not send the question.')).toBe('Could not send the question. Needs a connection.');
    expect(requestErrorMessage('nonsense', 'That did not work')).toBe('That did not work.');
  });
});
