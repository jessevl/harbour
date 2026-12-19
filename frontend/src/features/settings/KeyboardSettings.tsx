/**
 * @file KeyboardSettings.tsx
 * @description Settings › Keyboard: every key Harbour answers to, in the groups the `?` sheet uses (Everywhere, Go to, Mail, Calendar), each group on one card of the settings kit with Frameer's keycaps.
 * Used by: the settings page.
 */
import { ShortcutList } from '@frameer/components';
import { SHORTCUT_ROWS } from '@/lib/shortcuts';
import { groupRows } from '@/ui/shortcutGroups';
import { Group } from '@frameer/settings';

export function KeyboardSettings() {
  return (
    <div className="space-y-6" data-testid="shortcut-list">
      {groupRows(SHORTCUT_ROWS).map(({ group, rows }) => (
        <Group key={group} title={group}>
          <div className="px-3.5 py-1">
            <ShortcutList rows={rows} caption={group} testId={`shortcut-list-${group}`} />
          </div>
        </Group>
      ))}
    </div>
  );
}
