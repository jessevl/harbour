/**
 * @file richText.test.ts
 * @vitest-environment jsdom
 * @description The editor's serializers against shared/compose-vectors.json (the file the Go sanitizer runs too): HTML in, through the editor's nodes, to canonical HTML and plain text; plain text in to HTML; and the paste reduction (scripts, styles, attributes, unsafe links and hidden text dropped, formatting kept).
 * Used by: Vitest.
 */
import { describe, expect, it } from 'vitest';
import vectors from '@shared/compose-vectors.json';
import { bodyOf, modelHtml, modelNodes, modelText, nodesModel, nodesOfBody, nodesOfHtml, nodesOfText } from './richOut';
import { htmlToModel, textToModel } from './richRead';
import { composeHref, type RichBlock } from './richText';

describe('shared/compose-vectors.json', () => {
  it('has the cases', () => {
    expect(vectors.html.length).toBeGreaterThanOrEqual(20);
    expect(vectors.text.length).toBeGreaterThanOrEqual(6);
  });

  it.each(vectors.html.map((c) => [c.name, c] as const))('html: %s', (_name, c) => {
    const model = htmlToModel(c.in);
    expect(modelHtml(model)).toBe(c.html);
    expect(modelText(model)).toBe(c.text);
    // Through the editor's nodes and back: the same HTML and text (nothing opens as one empty line).
    expect(bodyOf(modelNodes(model))).toEqual(c.html === '' ? { html: '<p><br></p>', text: '' } : { html: c.html, text: c.text });
  });

  it.each(vectors.text.map((c) => [c.name, c] as const))('text: %s', (_name, c) => {
    expect(modelHtml(textToModel(c.in))).toBe(c.html);
    expect(bodyOf(nodesOfText(c.in)).html).toBe(c.html);
  });
});

describe('the editor nodes', () => {
  const nodes: RichBlock[] = [
    { type: 'paragraph', children: [{ text: 'A ' }, { text: 'bold', bold: true }, { text: ' word and ' }, { type: 'link', url: 'https://example.org/plan', children: [{ text: 'the plan' }] }, { text: '' }] },
    { type: 'bulleted-list', children: [{ type: 'list-item', children: [{ text: 'Bread' }] }, { type: 'list-item', children: [{ text: 'Milk', italic: true }] }] },
    { type: 'numbered-list', children: [{ type: 'list-item', children: [{ text: 'First' }] }] },
    { type: 'quote', children: [{ type: 'paragraph', children: [{ text: 'You asked' }] }] },
    { type: 'paragraph', children: [{ text: '' }] },
    { type: 'paragraph', children: [{ text: 'Jelle' }] },
  ];

  it('write the canonical HTML and a clean plain text', () => {
    expect(bodyOf(nodes)).toEqual({
      html: '<p>A <strong>bold</strong> word and <a href="https://example.org/plan">the plan</a></p><ul><li>Bread</li><li><em>Milk</em></li></ul><ol><li>First</li></ol><blockquote><p>You asked</p></blockquote><p><br></p><p>Jelle</p>',
      text: 'A bold word and the plan <https://example.org/plan>\n- Bread\n- Milk\n1. First\n> You asked\n\nJelle',
    });
  });

  it('come back from their HTML as they were (a saved draft reopens with its formatting)', () => {
    const { html, text } = bodyOf(nodes);
    expect(nodesOfBody({ html, text })).toEqual(nodes);
  });

  it('keep a typed line break, also at the end of a line', () => {
    const soft: RichBlock[] = [{ type: 'paragraph', children: [{ text: 'one\ntwo\n' }] }];
    const { html, text } = bodyOf(soft);
    expect(html).toBe('<p>one<br>two<br><br></p>');
    expect(text).toBe('one\ntwo');
    expect(nodesOfBody({ html, text })).toEqual(soft);
  });

  it('an empty editor is one empty line, and a body saved as text opens as its lines', () => {
    expect(bodyOf([{ type: 'paragraph', children: [{ text: '' }] }])).toEqual({ html: '<p><br></p>', text: '' });
    expect(nodesOfBody({ html: '', text: '' })).toEqual([{ type: 'paragraph', children: [{ text: '' }] }]);
    expect(nodesModel(nodesOfBody({ html: '', text: 'Hi\n- a' }))).toEqual(textToModel('Hi\n- a'));
  });
});

describe('paste', () => {
  it('keeps the formatting of the set and drops everything else', () => {
    const pasted = nodesOfHtml(
      '<meta charset="utf-8"><div style="font-family:Arial"><span style="font-weight:700">Heads up</span>: <b>bring</b> <i>boots</i>, see <a href="https://club.example/x" target="_blank" onclick="x()">the page</a><script>steal()</script><img src="https://t.example/p.gif"><span style="display:none">tracking</span></div><ol><li>One</li></ol><blockquote>Old</blockquote><a href="javascript:alert(1)">bad</a>',
    );
    expect(bodyOf(pasted).html).toBe('<p>Heads up: <strong>bring</strong> <em>boots</em>, see <a href="https://club.example/x">the page</a></p><ol><li>One</li></ol><blockquote><p>Old</p></blockquote><p>bad</p>');
  });

  it('reads pasted text as lines, quotes, lists and links', () => {
    expect(bodyOf(nodesOfText('Bring:\n- boots\n> see https://club.example/x')).html).toBe('<p>Bring:</p><ul><li>boots</li></ul><blockquote><p>see <a href="https://club.example/x">https://club.example/x</a></p></blockquote>');
  });

  it('allows only http, https, mailto and tel addresses', () => {
    expect(composeHref('https://example.org/a')).toBe('https://example.org/a');
    expect(composeHref('mailto:wil@example.org')).toBe('mailto:wil@example.org');
    expect(composeHref('tel:+31612345678')).toBe('tel:+31612345678');
    for (const bad of ['javascript:alert(1)', 'jav\tascript:alert(1)', 'data:text/html,x', '/relative', 'https:///nohost', 'ftp://example.org', 'vbscript:x', 'mailto:']) expect(composeHref(bad)).toBe('');
  });
});

describe('the formats in the editor nodes', () => {
  const nodes: RichBlock[] = [
    { type: 'heading', children: [{ text: 'Plans ' }, { text: 'now', underline: true }] },
    { type: 'paragraph', children: [{ text: 'a ' }, { text: 'struck', strike: true }, { text: ' ' }, { text: 'all', bold: true, italic: true, underline: true, strike: true }] },
    {
      type: 'bulleted-list',
      children: [
        { type: 'list-item', children: [{ text: 'One' }] },
        { type: 'list-item', depth: 1, children: [{ text: 'Two' }] },
        { type: 'list-item', depth: 2, children: [{ text: 'Three' }] },
        { type: 'list-item', depth: 3, children: [{ text: 'Four' }] },
        { type: 'list-item', depth: 1, children: [{ text: 'Back' }] },
        { type: 'list-item', children: [{ text: 'Top' }] },
      ],
    },
  ];

  it('write the canonical HTML and a plain text without underline and strikethrough', () => {
    expect(bodyOf(nodes)).toEqual({
      html: '<h3>Plans <u>now</u></h3><p>a <s>struck</s> <strong><em><u><s>all</s></u></em></strong></p><ul><li>One<ul><li>Two<ul><li>Three<ul><li>Four</li></ul></li></ul></li><li>Back</li></ul></li><li>Top</li></ul>',
      text: 'Plans now\na struck all\n- One\n  - Two\n    - Three\n      - Four\n  - Back\n- Top',
    });
  });

  it('come back from their HTML as they were', () => {
    const { html, text } = bodyOf(nodes);
    expect(nodesOfBody({ html, text })).toEqual(nodes);
  });

  it('never nest an item more than one level under the one before, or past four levels', () => {
    const deep: RichBlock[] = [
      {
        type: 'numbered-list',
        children: [
          { type: 'list-item', depth: 2, children: [{ text: 'a' }] },
          { type: 'list-item', depth: 3, children: [{ text: 'b' }] },
          { type: 'list-item', depth: 9, children: [{ text: 'c' }] },
        ],
      },
    ];
    expect(bodyOf(deep).html).toBe('<ol><li>a<ol><li>b<ol><li>c</li></ol></li></ol></li></ol>');
  });

  it('numbers each nested numbered list from 1 in the text', () => {
    const lists: RichBlock[] = [
      {
        type: 'numbered-list',
        children: [
          { type: 'list-item', children: [{ text: 'a' }] },
          { type: 'list-item', depth: 1, children: [{ text: 'b' }] },
          { type: 'list-item', depth: 1, children: [{ text: 'c' }] },
          { type: 'list-item', children: [{ text: 'd' }] },
          { type: 'list-item', depth: 1, children: [{ text: 'e' }] },
        ],
      },
    ];
    expect(bodyOf(lists).text).toBe('1. a\n  1. b\n  2. c\n2. d\n  1. e');
  });
});
