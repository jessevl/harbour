/**
 * @file MailListSettings.tsx
 * @description Settings › Mail list: how tall a mail row is (Comfortable or Compact, kept on this device: mailPrefsStore), whether organisations' logos show on their avatars (Sender logos, on this device; off asks for none) and the row's quick actions (four on hover, a swipe each way on the phone), picked on a picture of a row and kept on the person (QuickActionsSettings).
 * Used by: the settings page.
 */
import { SettingsSectionHeader } from '@frameer/components';
import { useMailPrefs } from '@/stores/mailPrefsStore';
import { DensityCard, Group, Row, Switch } from '@frameer/settings';
import { QuickActionsSettings } from './QuickActionsSettings';

export function MailListSettings() {
  const listDensity = useMailPrefs((s) => s.listDensity);
  const setListDensity = useMailPrefs((s) => s.setListDensity);
  const senderLogos = useMailPrefs((s) => s.senderLogos);
  const setSenderLogos = useMailPrefs((s) => s.setSenderLogos);
  return (
    <div className="space-y-6" data-testid="mail-list-settings">
      <section aria-label="Rows" className="space-y-2.5">
        <SettingsSectionHeader title="Rows" />
        <div className="flex gap-2.5">
          <DensityCard value="comfortable" label="Comfortable" current={listDensity} onPick={setListDensity} />
          <DensityCard value="compact" label="Compact" current={listDensity} onPick={setListDensity} />
        </div>
      </section>
      <Group label="Senders" foot="Asked of each organisation's own site, never of anyone else.">
        <Row line="photos" label="Sender logos" control={<Switch label="Sender logos" on={senderLogos} onChange={setSenderLogos} />} testId="sender-logos" />
      </Group>
      <section aria-label="Quick actions" className="space-y-2.5">
        <SettingsSectionHeader title="Quick actions" description="Tap a slot, then an action." />
        <QuickActionsSettings />
      </section>
    </div>
  );
}
