/**
 * @file AddCareButton.tsx
 * @description The "Add care" button at the top of Settings › Care plan: it opens Add care, empty, as a dialog (a sheet on a phone). Adults only; the plan shows it only to them.
 * Used by: the plan page.
 */
import { LineIcon } from '@frameer/icons/LineIcon';
import { OUTLINE } from '@/ui/care/careClasses';
import { useOpenCareForm } from './useCareForm';

export function AddCareButton() {
  const open = useOpenCareForm();
  return (
    <button type="button" onClick={() => open({ kind: 'add', seed: {} })} className={`${OUTLINE} max-sm:h-11`}>
      <LineIcon name="handoff" size={18} />
      Add care
    </button>
  );
}
