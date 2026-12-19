/**
 * @file NavigationBlocker.tsx
 * @description Stops navigation while a form has unsaved changes and asks whether to leave. Also warns when the tab is closed or reloaded.
 *
 * Uses the router's resolver API. The question is Frameer's modal with its footer.
 * Used by: the app shell.
 */
import { useBlocker } from '@tanstack/react-router';
import { Modal, ModalFooter } from '@frameer/components';
import { useNavigationBlockerStore } from '@frameer/stores';

export function NavigationBlocker() {
  const isDirty = useNavigationBlockerStore((s) => s.isDirty);
  const blocker = useBlocker({ shouldBlockFn: () => isDirty, enableBeforeUnload: () => isDirty, withResolver: true });

  const stay = () => blocker.reset?.();
  const leave = () => {
    useNavigationBlockerStore.getState().clearAllDirty();
    blocker.proceed?.();
  };

  return (
    <Modal
      isOpen={blocker.status === 'blocked'}
      onClose={stay}
      title="Leave without saving?"
      size="sm"
      footer={<ModalFooter onCancel={stay} cancelLabel="Keep editing" onSubmit={leave} submitLabel="Leave" submitVariant="danger" />}
    >
      <p className="text-sm text-[var(--ink-2)]">What you typed on this page is not saved yet.</p>
    </Modal>
  );
}
