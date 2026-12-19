/**
 * @file UnsentChangesModal.tsx
 * @description The question asked before signing out while changes were made that have not reached the server: "3 changes not sent yet". Signing out empties this device, so those changes would be lost; they are never sent as the next person. The person can stay signed in (they go out when the connection is back) or sign out and drop them.
 * Used by: the root layout.
 */
import { Button, Modal, ModalFooter } from '@frameer/components';

interface UnsentChangesModalProps {
  /** How many changes have not been sent; the modal is open when it is above 0. */
  count: number;
  onStay: () => void;
  onDiscard: () => void;
}

export function UnsentChangesModal({ count, onStay, onDiscard }: UnsentChangesModalProps) {
  return (
    <Modal
      isOpen={count > 0}
      onClose={onStay}
      title={`${count} ${count === 1 ? 'change' : 'changes'} not sent yet`}
      footer={
        <ModalFooter className="w-full">
          <Button variant="secondary" className="flex-1 justify-center" onClick={onStay}>
            Stay signed in
          </Button>
          <Button variant="primary" className="flex-1 justify-center" onClick={onDiscard}>
            Sign out and drop them
          </Button>
        </ModalFooter>
      }
    >
      <p className="py-4 text-[var(--ink-2)]">Harbour could not reach the server for {count === 1 ? 'this change' : 'these changes'}. Signing out empties this device, so {count === 1 ? 'it is' : 'they are'} lost. Stay signed in and {count === 1 ? 'it goes' : 'they go'} out when the connection is back.</p>
    </Modal>
  );
}
