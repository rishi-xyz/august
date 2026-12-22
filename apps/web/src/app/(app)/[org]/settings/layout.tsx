import { SectionTabs } from "@/components/app/section-tabs";
import { PageHeader } from "@/components/ui/page-header";
import { settingsNav } from "@/config/nav";

/** `/[org]/settings/*`: the settings title and tabs around each settings page. */
export default function SettingsLayout({ children }: LayoutProps<"/[org]/settings">) {
  return (
    <>
      <PageHeader
        title="Settings"
        description="Your org, its members, GitHub connection and runners, and your sign-in sessions."
      />
      <SectionTabs label="Settings" section="settings" items={settingsNav} />
      {children}
    </>
  );
}
