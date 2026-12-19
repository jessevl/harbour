/**
 * @file CompassSettings.test.tsx
 * @description Settings › Compass: the status line in words; under Yard no address or token fields; standalone the address row opens to Address, Token and Save; a feature switch saves as it is flipped; Test says what it found; without Compass the page says "Not set up" and shows no switches.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { CompassStatus } from '@/api/compassApi';
import { compassValue, testWords } from '@/lib/compassWords';
import { CompassSettings } from './CompassSettings';

const api = vi.hoisted(() => ({ getCompass: vi.fn(), patchCompass: vi.fn(), testCompass: vi.fn() }));
vi.mock('@/api/compassApi', async (importOriginal) => ({ ...(await importOriginal<object>()), ...api }));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => null }));
vi.mock('@frameer/components', () => ({ toastError: vi.fn(), Input: ({ label, ...rest }: { label: string } & React.InputHTMLAttributes<HTMLInputElement>) => <input aria-label={label} {...rest} /> }));

const on = { gist: true, lines: true, replies: true, recipe: true };
const status = (over: Partial<CompassStatus> = {}): CompassStatus => ({ configured: true, managed: true, ready: true, loading: false, model: 'Qwen3.5-4B', device: 'cpu', can: on, url: 'http://compass:8040', tokenSet: true, switches: on, ...over });

beforeEach(() => vi.clearAllMocks());

describe('compassValue', () => {
  it('says where Compass stands', () => {
    expect(compassValue(status())).toBe('Qwen3.5-4B on the CPU');
    expect(compassValue(status({ device: 'cuda' }))).toBe('Qwen3.5-4B on the GPU');
    expect(compassValue(status({ ready: false }))).toBe('Not answering');
    expect(compassValue(status({ configured: false }))).toBe('Not set up');
  });
  it('says what a test found', () => {
    expect(testWords({ ok: false, message: 'Compass does not know this token', version: '', device: '', model: '', loading: false, missing: [] })).toBe('Compass does not know this token');
    expect(testWords({ ok: true, message: '', version: '0.1.0', device: 'cpu', model: 'Qwen3.5-4B', loading: false, missing: ['recipe'] })).toBe('Connected · Compass 0.1.0 · Qwen3.5-4B on the CPU · without Recipes to meals');
  });
});

describe('CompassSettings', () => {
  it('under Yard shows no address and saves a switch as it is flipped', async () => {
    api.getCompass.mockResolvedValue(status());
    api.patchCompass.mockResolvedValue(status({ switches: { ...on, gist: false } }));
    render(<CompassSettings />);
    expect(await screen.findByText('Qwen3.5-4B on the CPU')).toBeInTheDocument();
    expect(screen.queryByTestId('compass-address')).toBeNull();
    fireEvent.click(screen.getByRole('switch', { name: 'Thread gist' }));
    await waitFor(() => expect(api.patchCompass).toHaveBeenCalledWith({ switches: { gist: false } }));
  });

  it('standalone takes an address and a token, and tests them', async () => {
    api.getCompass.mockResolvedValue(status({ managed: false, url: '', tokenSet: false, configured: false, ready: false }));
    api.patchCompass.mockResolvedValue(status({ managed: false }));
    api.testCompass.mockResolvedValue({ ok: true, message: '', version: '0.1.0', device: 'cpu', model: 'Qwen3.5-4B', loading: false, missing: [] });
    render(<CompassSettings />);
    expect(await screen.findByText('Not set up')).toBeInTheDocument();
    expect(screen.queryByRole('switch')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Address/ }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Address' }), { target: { value: 'http://compass:8040' } });
    fireEvent.change(screen.getByLabelText('Token'), { target: { value: 'secret' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(api.patchCompass).toHaveBeenCalledWith({ url: 'http://compass:8040', token: 'secret' }));
    fireEvent.click(await screen.findByTestId('compass-test'));
    expect(await screen.findByTestId('compass-test-result')).toHaveTextContent('Connected · Compass 0.1.0');
  });
});
