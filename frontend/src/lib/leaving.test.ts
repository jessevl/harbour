/**
 * @file leaving.test.ts
 * @vitest-environment jsdom
 * @description markLeaving marks the row and the open pane of a leaving thread, and nothing else.
 */
import { afterEach, describe, expect, it } from 'vitest';
import { markLeaving } from './leaving';

afterEach(() => {
  document.body.innerHTML = '';
});

describe('markLeaving', () => {
  it('marks the row and the open pane of the thread', () => {
    document.body.innerHTML = '<ul><li data-thread="a"></li><li data-thread="b"></li></ul><article data-open-thread="a"></article><article data-open-thread="c"></article>';
    markLeaving(['a']);
    expect(document.querySelectorAll('[data-leaving]')).toHaveLength(2);
    expect(document.querySelector('[data-thread="a"]')?.hasAttribute('data-leaving')).toBe(true);
    expect(document.querySelector('[data-thread="b"]')?.hasAttribute('data-leaving')).toBe(false);
    expect(document.querySelector('[data-open-thread="c"]')?.hasAttribute('data-leaving')).toBe(false);
  });

  it('on a phone takes the large title too and sets the list header height', () => {
    document.body.innerHTML = '<main id="main"><div data-testid="large-title">Subject</div><div data-testid="phone-thread" data-open-thread="a"></div></main>';
    markLeaving(['a']);
    expect(document.querySelector('[data-testid="large-title"]')?.hasAttribute('data-leaving')).toBe(true);
    expect(document.getElementById('main')?.style.getPropertyValue('--phone-top')).toBe('calc(var(--phone-bar) + 6px)');
  });

  it('leaves the header alone when no phone sheet was open', () => {
    document.body.innerHTML = '<main id="main"><div data-testid="large-title">Title</div></main><li data-thread="a"></li>';
    markLeaving(['a']);
    expect(document.querySelector('[data-testid="large-title"]')?.hasAttribute('data-leaving')).toBe(false);
  });

  it('marks every thread of a selection and survives odd ids', () => {
    document.body.innerHTML = '<li data-thread="a"></li><li data-thread="b"></li><li data-thread="c&quot;d"></li>';
    markLeaving(['a', 'b', 'c"d']);
    expect(document.querySelectorAll('[data-leaving]')).toHaveLength(3);
  });
});
