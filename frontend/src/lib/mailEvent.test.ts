/**
 * @file mailEvent.test.ts
 * @description The event made from a dropped mail: the title without Re/Fwd, all day, the Message-ID as its source, an attachment's name in the notes; who it is for at first.
 */
import { describe, expect, it } from 'vitest';
import { dropEventDraft, eventTitle, mailEventFor } from './mailEvent';

describe('mailEvent', () => {
  it('strips replies and forwards from the title', () => {
    expect(eventTitle('Re: Fwd: Sports day')).toBe('Sports day');
    expect(eventTitle('Re:')).toBe('Re:');
  });
  it('makes an all-day draft that carries its source', () => {
    expect(dropEventDraft('Re: Sports day', '2026-11-11', '<a@b>')).toMatchObject({ title: 'Sports day', day: '2026-11-11', from: null, to: null, source: '<a@b>', calendar: 'personal' });
    expect(dropEventDraft('Sports day', '2026-11-11', '<a@b>').notes).toBeUndefined();
  });
  it('puts an attachment name in the notes', () => {
    expect(dropEventDraft('Trip', '2026-11-11', '<a@b>', 'plan.pdf').notes).toBe('plan.pdf');
  });
  it('is for nobody until chosen unless a person is given', () => {
    expect(dropEventDraft('Trip', '2026-11-11', '<a@b>').for).toEqual([]);
    expect(dropEventDraft('Trip', '2026-11-11', '<a@b>', undefined, ['jelle']).for).toEqual(['jelle']);
  });
});

describe('mailEventFor', () => {
  it('is the signed-in person for a mail in their own account', () => {
    expect(mailEventFor({ home: false, owner: 'jelle' }, 'jelle')).toEqual(['jelle']);
  });
  it('is nobody for the Home mailbox, which is the household’s', () => {
    expect(mailEventFor({ home: true, owner: '' }, 'jelle')).toEqual([]);
  });
  it('is nobody for another person’s account, an unknown account or no one signed in', () => {
    expect(mailEventFor({ home: false, owner: 'mila' }, 'jelle')).toEqual([]);
    expect(mailEventFor(undefined, 'jelle')).toEqual([]);
    expect(mailEventFor({ home: false, owner: 'jelle' }, undefined)).toEqual([]);
  });
});
