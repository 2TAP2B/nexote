"use client";

import { useNotes, type StartPage } from "@/lib/notes-context";
import { DropdownSetting, SettingGroup, SettingsPage } from "./ui";

const START_PAGES: { value: StartPage; label: string }[] = [
  { value: "last", label: "Where you left off" },
  { value: "dashboard", label: "Dashboard" },
  { value: "quick", label: "Quick notes" },
];

const isStartPage = (v: string): v is StartPage => START_PAGES.some((p) => p.value === v);

export function GeneralSettings() {
  const { settings, updateSettings } = useNotes();
  return (
    <SettingsPage title="General">
      <SettingGroup heading="Start-up">
        <DropdownSetting
          name="Open on start"
          description="What the app shows when you open it. Your open tabs stay either way."
          value={settings.startPage}
          options={START_PAGES}
          onChange={(v) => {
            if (isStartPage(v)) updateSettings({ startPage: v });
          }}
        />
      </SettingGroup>
    </SettingsPage>
  );
}
