/**
 * @file mailPrefsStore.test.ts
 * @description The mail preferences: density is chosen and kept, and the senders shown in their own colours are a set that is capped.
 */
import { beforeEach, describe, expect, it } from 'vitest';
import { useMailPrefs } from './mailPrefsStore';

beforeEach(() => useMailPrefs.setState({ listDensity: 'comfortable', originalColours: [] }));

describe('mailPrefsStore', () => {
  it('starts comfortable and keeps the choice', () => {
    expect(useMailPrefs.getState().listDensity).toBe('comfortable');
    useMailPrefs.getState().setListDensity('compact');
    expect(useMailPrefs.getState().listDensity).toBe('compact');
  });
  it('remembers a sender once, in lower case, and forgets it again', () => {
    const { setOriginalColours } = useMailPrefs.getState();
    setOriginalColours('News@Shop.example', true);
    setOriginalColours('news@shop.example', true);
    expect(useMailPrefs.getState().originalColours).toEqual(['news@shop.example']);
    setOriginalColours('news@shop.example', false);
    expect(useMailPrefs.getState().originalColours).toEqual([]);
  });
  it('ignores an empty address and caps the list', () => {
    const { setOriginalColours } = useMailPrefs.getState();
    setOriginalColours('  ', true);
    for (let i = 0; i < 205; i++) setOriginalColours(`a${i}@x.example`, true);
    const list = useMailPrefs.getState().originalColours;
    expect(list).toHaveLength(200);
    expect(list[0]).toBe('a5@x.example');
  });
});
