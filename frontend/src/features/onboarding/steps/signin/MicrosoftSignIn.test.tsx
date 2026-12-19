/**
 * @file MicrosoftSignIn.test.tsx
 * @description The Microsoft device code in onboarding is asked for once when the screen opens and again only when the person asks ("Use a different account"): the flow drawing the screen again with a new purpose object does not replace (and so stop) the code being typed.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Flow, Purpose } from '@/api/connectorsTypes';
import { MicrosoftSignIn } from './MicrosoftSignIn';

const flow = (id: string): Flow => ({ id, provider: 'microsoft', state: 'pending', userCode: 'ABCD-EFGH', verificationUri: 'https://microsoft.com/devicelogin', expiresAt: '2099-01-01T00:00:00Z', error: '', connector: null, authorizeUrl: '' });

const api = vi.hoisted(() => ({ start: vi.fn(), stop: vi.fn(() => Promise.resolve()), get: vi.fn(() => new Promise(() => undefined)) }));
vi.mock('@/api/connectorsApi', () => ({ startMicrosoft: api.start, stopFlow: api.stop, getFlow: api.get, subscribeFlow: () => () => undefined }));

const purpose = (): Purpose => ({ calendar: true, contacts: 'keep', mail: true, returnTo: '/onboarding' });

beforeEach(() => {
  vi.clearAllMocks();
  let n = 0;
  api.start.mockImplementation(() => Promise.resolve(flow(`f${++n}`)));
});

describe('Microsoft sign-in in onboarding', () => {
  it('keeps the code when the screen is drawn again with a new purpose object', async () => {
    const { rerender } = render(<MicrosoftSignIn purpose={purpose()} onDone={vi.fn()} />);
    expect(await screen.findByTestId('device-code')).toBeInTheDocument();
    rerender(<MicrosoftSignIn purpose={purpose()} onDone={vi.fn()} />);
    rerender(<MicrosoftSignIn purpose={purpose()} onDone={vi.fn()} />);
    expect(api.start).toHaveBeenCalledTimes(1);
    expect(api.stop).not.toHaveBeenCalled();
  });

  it('asks for a new code when the person asks for one, with the purpose of that moment', async () => {
    const { rerender } = render(<MicrosoftSignIn purpose={purpose()} onDone={vi.fn()} />);
    await screen.findByTestId('device-code');
    rerender(<MicrosoftSignIn purpose={{ ...purpose(), contacts: 'move' }} onDone={vi.fn()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Use a different account' }));
    expect(api.start).toHaveBeenCalledTimes(2);
    expect(api.start).toHaveBeenLastCalledWith(expect.objectContaining({ contacts: 'move' }));
  });
});
