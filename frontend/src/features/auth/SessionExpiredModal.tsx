/**
 * @file SessionExpiredModal.tsx
 * @description The prompt shown when the session ended while the app was open: it first tries to reconnect, and asks for a new sign-in only if that fails. Changes not sent yet stay on the device and go out after the same person signs in again (the queue pauses on the 401 instead of dropping them); it says how many.
 *
 * Used by: the root layout.
 */
import { useState } from 'react';
import { Button, ChromeIcon, Modal, ModalFooter } from '@frameer/components';
import { pb } from '@/api';
import { useSyncStore } from '@/stores/syncStore';

interface SessionExpiredModalProps {
  isOpen: boolean;
  /** Sign in again from the sign-in screen. */
  onSignIn: () => void;
}

export function SessionExpiredModal({ isOpen, onSignIn }: SessionExpiredModalProps) {
  const [reconnecting, setReconnecting] = useState(false);
  const [failed, setFailed] = useState(false);
  const pending = useSyncStore((s) => s.pendingCount);

  // If the server still accepts the token, a refresh brings the session back without a password.
  const reconnect = async () => {
    setReconnecting(true);
    setFailed(false);
    try {
      await pb.collection('users').authRefresh();
      window.location.reload();
    } catch {
      setFailed(true);
    } finally {
      setReconnecting(false);
    }
  };

  return (
    <Modal
      isOpen={isOpen}
      onClose={onSignIn}
      title="Session expired"
      showCloseButton={false}
      footer={
        <ModalFooter className="w-full">
          {failed ? (
            <Button variant="primary" className="flex-1 justify-center" onClick={onSignIn}>
              <ChromeIcon name="refresh" className="h-4 w-4" />
              Sign in
            </Button>
          ) : (
            <Button variant="primary" className="flex-1 justify-center" onClick={() => void reconnect()} disabled={reconnecting}>
              <ChromeIcon name={reconnecting ? 'loader' : 'refresh'} className={`h-4 w-4 ${reconnecting ? 'animate-spin' : ''}`} />
              {reconnecting ? 'Reconnecting…' : 'Reconnect'}
            </Button>
          )}
        </ModalFooter>
      }
    >
      <div className="py-4 text-center">
        <p className="mb-2 text-[var(--ink-2)]">Your session has expired. This can happen after a period of inactivity.</p>
        <p className="text-sm text-[var(--ink-2)]">{failed ? 'We could not reconnect automatically. Please sign in again to continue.' : 'Reconnect to carry on where you were.'}</p>
        {pending > 0 ? (
          <p className="mt-2 text-sm text-[var(--ink-2)]">
            {pending === 1 ? '1 change has' : `${pending} changes have`} not been sent yet. {pending === 1 ? 'It stays' : 'They stay'} on this device and {pending === 1 ? 'goes' : 'go'} out when you are signed in again.
          </p>
        ) : null}
      </div>
    </Modal>
  );
}
