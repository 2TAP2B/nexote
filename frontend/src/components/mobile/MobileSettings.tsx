"use client";

import { ChevronLeft, ChevronRight, Server, X } from "lucide-react";
import { useTheme } from "next-themes";
import { Fragment, useEffect, useMemo, useState } from "react";

import { useAuth } from "@/components/auth/AuthProvider";
import { UserAvatar } from "@/components/spaces/SpaceAvatar";
import { api, type AuthUser } from "@/lib/api";
import { isAndroidApp } from "@/lib/app-info";
import { useLocalSync } from "@/lib/local-sync";
import { COLOR_SCHEMES, THEME_MODES } from "@/components/settings/AppearanceSettings";
import {
  requestedCategory,
  settingsNav,
  type SettingsCategory,
  type SettingsCategoryId,
} from "@/components/settings/categories";
import { SettingsPlatformProvider } from "@/components/settings/ui";
import { useAndroidBack } from "@/lib/android-back";

type Props = {
  open: boolean;
  onClose: () => void;
  colorScheme: string;
  onColorSchemeChange: (scheme: string) => void;
};

/** Mobile settings: a list of categories, each opening the shared section page. */
export default function MobileSettings({ open, onClose, colorScheme, onColorSchemeChange }: Props) {
  const { theme } = useTheme();
  const { user, local, remote } = useAuth();
  const remoteRole = remote?.role ?? null;
  const NAV = useMemo(() => settingsNav(user.role, "mobile", local, remoteRole), [user.role, local, remoteRole]);
  const CATEGORIES = NAV.flatMap((group) => group.categories);
  const [page, setPage] = useState<SettingsCategoryId | null>(null);
  // Back leaves a page for the list first, then closes settings.
  useAndroidBack(onClose, open);
  useAndroidBack(() => setPage(null), open && CATEGORIES.some((c) => c.id === page));

  useEffect(() => {
    if (!open) setPage(null);
  }, [open]);

  // `nexote:open-settings` with a category opens straight at that page (the
  // shell opens the overlay on the same event).
  useEffect(() => {
    const onOpen = (e: Event) => {
      const id = requestedCategory(e);
      if (id) setPage(id);
    };
    window.addEventListener("nexote:open-settings", onOpen);
    return () => window.removeEventListener("nexote:open-settings", onOpen);
  }, []);

  if (!open) return null;

  const current = page ? CATEGORIES.find((c) => c.id === page) : undefined;
  const scheme = COLOR_SCHEMES.find((s) => s.value === (colorScheme || "default"))?.label ?? "Default";
  const mode = THEME_MODES.find((m) => m.value === theme)?.label ?? "Adapt to system";
  const values: Partial<Record<SettingsCategoryId, string>> = { appearance: `${scheme} · ${mode}` };

  return (
    <div role="dialog" aria-modal="true" aria-label="Settings" className="fixed inset-0 z-[60] flex flex-col bg-background text-foreground">
      <div
        className="flex shrink-0 items-center justify-between border-b border-border/70 px-3"
        style={{ paddingTop: "calc(env(safe-area-inset-top, 0px) + 12px)", paddingBottom: 12 }}
      >
        {current ? (
          <CircleBtn label="Back" onClick={() => setPage(null)}>
            <ChevronLeft size={22} />
          </CircleBtn>
        ) : (
          <span className="w-10" />
        )}
        <span className="text-lg font-semibold">{current?.label ?? "Settings"}</span>
        <CircleBtn label="Close settings" onClick={onClose}>
          <X size={20} />
        </CircleBtn>
      </div>

      {/* Keyed so every page opens at the top (and slides in). */}
      <div key={page ?? "root"} className="flex-1 overflow-y-auto overscroll-contain">
        <div className={current ? "nx-settings-page-in" : undefined}>
          {current ? (
            <SettingsPlatformProvider value="mobile">
              <current.Section colorScheme={colorScheme} onColorSchemeChange={onColorSchemeChange} />
            </SettingsPlatformProvider>
          ) : (
            <div className="px-4 pb-12 pt-1">
              {/* The account as a card on top (like the phone's own settings):
                  who is signed in, at a glance; it opens the Account page.
                  The app without a server offers pairing there instead. */}
              {CATEGORIES.some((c) => c.id === "account") ? (
                <AccountCard onClick={() => setPage("account")} />
              ) : (
                isAndroidApp &&
                CATEGORIES.some((c) => c.id === "server") && (
                  <button
                    type="button"
                    onClick={() => setPage("server")}
                    className="mt-4 flex w-full items-center gap-3.5 rounded-xl border border-border/70 bg-muted/40 px-3.5 py-3.5 text-left transition-colors active:bg-muted"
                  >
                    <span className="flex h-14 w-14 shrink-0 items-center justify-center rounded-full bg-primary/15 text-primary">
                      <Server size={24} />
                    </span>
                    <span className="flex min-w-0 flex-1 flex-col">
                      <span className="truncate text-[17px] font-semibold">Notes on this phone</span>
                      <span className="mt-0.5 text-[13px] leading-snug text-muted-foreground">
                        Pair with your Nexote server to sync, share spaces and manage your account
                      </span>
                    </span>
                    <ChevronRight size={18} className="shrink-0 text-muted-foreground" />
                  </button>
                )
              )}
              {NAV.map((group, i) => {
                const categories = group.categories.filter((c) => c.id !== "account");
                if (categories.length === 0) return null;
                return (
                  <section key={group.label ?? i} className="mt-6">
                    {group.label && (
                      <h3 className="mb-1.5 px-4 text-[13px] font-semibold text-muted-foreground">{group.label}</h3>
                    )}
                    <div className="overflow-hidden rounded-xl border border-border/70 bg-muted/40">
                      {categories.map((cat, j) => (
                        <Fragment key={cat.id}>
                          {j > 0 && <div className="ml-14 h-px bg-border/70" />}
                          <NavRow category={cat} value={values[cat.id]} onClick={() => setPage(cat.id)} />
                        </Fragment>
                      ))}
                    </div>
                  </section>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function NavRow({ category, value, onClick }: { category: SettingsCategory; value?: string; onClick: () => void }) {
  const Icon = category.icon;
  return (
    <button
      type="button"
      onClick={onClick}
      className="flex min-h-14 w-full items-center gap-3 px-3 transition-colors active:bg-muted"
    >
      <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-primary/15 text-primary">
        <Icon size={18} />
      </span>
      <span className="flex-1 text-left text-[15px] font-medium">{category.label}</span>
      {value && <span className="truncate text-xs text-muted-foreground">{value}</span>}
      <ChevronRight size={18} className="shrink-0 text-muted-foreground" />
    </button>
  );
}

function CircleBtn({ label, onClick, children }: { label: string; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-label={label}
      onClick={onClick}
      className="flex h-10 w-10 items-center justify-center rounded-full bg-muted/80 text-foreground transition-transform active:scale-95"
    >
      {children}
    </button>
  );
}

/** Who is signed in: the account here, or in the paired app the server
 *  account (its picture comes from the server). */
function AccountCard({ onClick }: { onClick: () => void }) {
  const { user, remote } = useAuth();
  const sync = useLocalSync().status;
  const [serverUser, setServerUser] = useState<AuthUser | null>(null);
  const remoteId = remote?.id ?? null;
  useEffect(() => {
    if (!remoteId) return;
    let live = true;
    api.me().then(
      (me) => live && setServerUser(me.user),
      () => {},
    );
    return () => {
      live = false;
    };
  }, [remoteId]);
  const shown: AuthUser =
    remote && sync?.connected
      ? (serverUser ?? { ...user, id: sync.user.id, username: sync.user.username, displayName: sync.user.displayName, role: remote.role, avatar: undefined })
      : user;
  let host = "";
  if (remote && sync?.connected) {
    try {
      host = new URL(sync.server).host;
    } catch {
      host = sync.server;
    }
  }
  return (
    <button
      type="button"
      onClick={onClick}
      className="mt-4 flex w-full items-center gap-3.5 rounded-xl border border-border/70 bg-muted/40 px-3.5 py-3.5 text-left transition-colors active:bg-muted"
    >
      <UserAvatar name={shown.displayName} userId={shown.id} avatar={shown.avatar} size={56} />
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="truncate text-[17px] font-semibold">{shown.displayName}</span>
        <span className="mt-0.5 truncate text-[13px] text-muted-foreground">
          @{shown.username} · {shown.role === "admin" ? "Admin" : "Member"}
        </span>
        <span className="mt-0.5 truncate text-xs text-muted-foreground">
          {host ? `Account on ${host}` : "Profile, passkeys, sign out"}
        </span>
      </span>
      <ChevronRight size={18} className="shrink-0 text-muted-foreground" />
    </button>
  );
}
