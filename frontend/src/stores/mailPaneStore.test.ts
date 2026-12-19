/**
 * @file mailPaneStore.test.ts
 * @vitest-environment jsdom
 * @description The mail sidebar's memory: one account open at a time, pins in the order pinned, hidden accounts, folded sections, and state kept per person id on the device.
 */
import { beforeEach, describe, expect, it } from 'vitest';
import { paneKey, useMailPaneStore } from './mailPaneStore';

const store = () => useMailPaneStore.getState();

beforeEach(() => {
  window.localStorage.clear();
  useMailPaneStore.setState({ person: '', folded: {}, open: '', openFolders: {}, pins: [], hidden: [] });
});

describe('mailPaneStore', () => {
  it('opens one account at a time and closes it when asked again', () => {
    store().load('p1');
    store().toggleAccount('a');
    store().toggleAccount('b');
    expect(store().open).toBe('b');
    store().toggleAccount('b');
    expect(store().open).toBe('');
  });

  it('reveals an account with the path to a folder', () => {
    store().load('p1');
    store().reveal('a', ['s', 's1']);
    expect(store().open).toBe('a');
    expect(store().openFolders).toEqual({ s: true, s1: true });
    store().setFolderOpen('s1', false);
    expect(store().openFolders).toEqual({ s: true });
  });

  it('pins in order, once, and unpins', () => {
    store().load('p1');
    store().pin('f2');
    store().pin('f1');
    store().pin('f2');
    expect(store().pins).toEqual(['f2', 'f1']);
    store().unpin('f2');
    expect(store().pins).toEqual(['f1']);
  });

  it('hides an account, closes it if open, and shows it again', () => {
    store().load('p1');
    store().toggleAccount('a');
    store().hide('a');
    expect(store().hidden).toEqual(['a']);
    expect(store().open).toBe('');
    store().show('a');
    expect(store().hidden).toEqual([]);
  });

  it('folds and unfolds a section', () => {
    store().load('p1');
    store().toggleSection('accounts');
    expect(store().folded).toEqual({ accounts: true });
    store().toggleSection('accounts');
    expect(store().folded).toEqual({});
  });

  it('keeps each person’s choices apart, on this device', () => {
    store().load('p1');
    store().pin('f1');
    store().hide('a');
    store().load('p2');
    expect(store().pins).toEqual([]);
    store().pin('f9');
    store().load('p1');
    expect(store().pins).toEqual(['f1']);
    expect(store().hidden).toEqual(['a']);
    expect(JSON.parse(window.localStorage.getItem(paneKey('p2')) ?? '{}')).toMatchObject({ pins: ['f9'] });
  });

  it('starts fresh from an unreadable entry and writes nothing before it knows the person', () => {
    window.localStorage.setItem(paneKey('p3'), '{nope');
    store().load('p3');
    expect(store().pins).toEqual([]);
    store().load('');
    store().pin('x');
    expect(window.localStorage.length).toBe(1);
  });
});
