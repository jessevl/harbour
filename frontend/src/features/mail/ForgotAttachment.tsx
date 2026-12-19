/**
 * @file ForgotAttachment.tsx
 * @description "Send without an attachment?": the question Send asks when the words the person wrote say a file comes with the mail ("attached", "bijlage") and nothing is attached (lib/forgotAttachment). **Attach a file** opens the file picker and sends nothing; **Send anyway** sends as asked (now or later); Escape or the close button sends nothing.
 * Used by: the compose body.
 */
import { Button, Modal, ModalFooter } from '@frameer/components';

interface Props {
  /** What the question says ("Your mail says “attached”, but nothing is attached."); null while nothing is asked. */
  reason: string | null;
  onSend: () => void;
  onAttach: () => void;
  onClose: () => void;
}

export function ForgotAttachment({ reason, onSend, onAttach, onClose }: Props) {
  return (
    <Modal
      isOpen={reason !== null}
      onClose={onClose}
      title="Send without an attachment?"
      footer={
        <ModalFooter className="w-full">
          <Button variant="secondary" className="flex-1 justify-center" onClick={onSend}>
            Send anyway
          </Button>
          <Button variant="primary" className="flex-1 justify-center" onClick={onAttach}>
            Attach a file
          </Button>
        </ModalFooter>
      }
    >
      <p className="py-4 text-[var(--ink-2)]">{reason}</p>
    </Modal>
  );
}
