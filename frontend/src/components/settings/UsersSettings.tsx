"use client";

import { Check, ChevronDown, Copy, LifeBuoy, Link2, MoreHorizontal, ShieldCheck, UserCheck, UserRound, UserX, X } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import { ActionMenu, anchorBelow, type MenuAnchor } from "@/components/ActionMenu";
import { useAuth } from "@/components/auth/AuthProvider";
import { ConfirmDialog } from "@/components/ResponsiveDialog";
import { UserAvatar } from "@/components/spaces/SpaceAvatar";
import { api, type AdminInvite, type AdminUser, type UserRole } from "@/lib/api";
import { copyText } from "@/lib/clipboard";
import {
  ActionRow,
  Dropdown,
  IconButton,
  SettingGroup,
  SettingItem,
  SettingsPage,
  StatusText,
  cx,
  errorText,
  useIsMobileSettings,
  type Status,
} from "./ui";

const ROLES = [
  { value: "member", label: "Member" },
  { value: "admin", label: "Admin" },
] as const satisfies readonly { value: UserRole; label: string }[];

const dateFormat: Intl.DateTimeFormatOptions = { year: "numeric", month: "short", day: "numeric" };
const day = (iso: string) => new Date(iso).toLocaleDateString(undefined, dateFormat);

/** A link that is only shown once (its token isn't stored readably). */
type FreshLink = { title: string; url: string; expiresAt: string };

const ROLE_HINT: Record<UserRole, string> = {
  member: "Works in the spaces they own or are invited to.",
  admin: "Also manages users, invites, git sync and lookup keys.",
};

/** Admins: accounts, invite links, recovery links. */
export function UsersSettings() {
  const { user, remote } = useAuth();
  // The Android app manages the paired server's accounts: "you" is that account.
  const meId = remote?.id ?? user.id;
  const [users, setUsers] = useState<AdminUser[] | null>(null);
  const [invites, setInvites] = useState<AdminInvite[] | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [inviteRole, setInviteRole] = useState<UserRole>("member");
  const [fresh, setFresh] = useState<FreshLink | null>(null);
  const [copied, setCopied] = useState(false);
  // The account whose actions are open, and where the menu sits.
  const [menu, setMenu] = useState<{ user: AdminUser; at: MenuAnchor } | null>(null);
  const [confirmDeactivate, setConfirmDeactivate] = useState<AdminUser | null>(null);
  const [showOld, setShowOld] = useState(false);
  const mobile = useIsMobileSettings();

  const load = useCallback(async () => {
    try {
      const [u, i] = await Promise.all([api.adminListUsers(), api.adminListInvites()]);
      setUsers(u.users);
      setInvites(i.invites);
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't load users") });
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const act = async (action: () => Promise<unknown>, failure: string) => {
    setStatus(null);
    try {
      await action();
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, failure) });
    }
    await load();
  };

  const showLink = (link: FreshLink) => {
    setCopied(false);
    setFresh(link);
  };

  const createInvite = () =>
    act(async () => {
      const inv = await api.adminCreateInvite(inviteRole);
      showLink({ title: `Invite link (${inviteRole})`, url: inv.url, expiresAt: inv.expiresAt });
    }, "Couldn't create the invite");

  const createRecovery = (u: AdminUser) =>
    act(async () => {
      const link = await api.adminCreateRecovery(u.id);
      showLink({ title: `Recovery link for ${u.displayName}`, url: link.url, expiresAt: link.expiresAt });
    }, "Couldn't create the recovery link");

  const copy = async () => {
    if (fresh && (await copyText(fresh.url))) {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    }
  };

  const setRole = (u: AdminUser, role: UserRole) =>
    u.role === role ? undefined : void act(() => api.adminUpdateUser(u.id, { role }), "Couldn't change the role");
  const setDisabled = (u: AdminUser, disabled: boolean) =>
    void act(() => api.adminUpdateUser(u.id, { disabled }), disabled ? "Couldn't deactivate" : "Couldn't reactivate");

  const pending = invites?.filter((i) => i.status === "pending") ?? [];
  const old = invites?.filter((i) => i.status !== "pending") ?? [];
  const active = users?.filter((u) => !u.disabled).length ?? 0;

  return (
    <SettingsPage title="Users">
      {status && (
        <p className="mt-4 px-1 text-sm">
          <StatusText status={status} />
        </p>
      )}

      {fresh && (
        <SettingGroup
          heading={fresh.title}
          description={`Single use, valid until ${day(fresh.expiresAt)}. Send it privately: it's shown only now.`}
        >
          <div className="px-4 pb-1 pt-3">
            <div className="select-all break-all rounded-lg border border-border bg-background px-3 py-2.5 font-mono text-[12px] leading-relaxed text-foreground">
              {fresh.url}
            </div>
          </div>
          <ActionRow onClick={() => void copy()}>
            {copied ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
            {copied ? "Copied" : "Copy link"}
          </ActionRow>
        </SettingGroup>
      )}

      <SettingGroup
        heading="Invite someone"
        description="New accounts join with a single-use link (valid 7 days). The person opens it and creates a passkey."
      >
        <SettingItem name="Role" description={ROLE_HINT[inviteRole]}>
          <Dropdown label="Role for the invite" value={inviteRole} options={ROLES} onChange={setInviteRole} />
        </SettingItem>
        <ActionRow onClick={() => void createInvite()}>
          <Link2 className="h-4 w-4" />
          Create invite link
        </ActionRow>
      </SettingGroup>

      <SettingGroup
        heading={users ? `Accounts · ${active} active${users.length > active ? `, ${users.length - active} deactivated` : ""}` : "Accounts"}
        description={
          remote
            ? "The accounts on the server this device is paired with. Changes need a connection."
            : `${mobile ? "Tap" : "Click"} an account for its role, a recovery link or to deactivate it.`
        }
      >
        {users === null ? (
          <SettingItem name="Loading…" />
        ) : (
          users.map((u) => (
            <UserRow
              key={u.id}
              user={u}
              self={u.id === meId}
              onOpen={(el) => setMenu({ user: u, at: anchorBelow(el) })}
            />
          ))
        )}
      </SettingGroup>

      <SettingGroup
        heading={invites ? `Open links · ${pending.length}` : "Open links"}
        description="Invite and recovery links that haven't been used yet. Revoke one to make it stop working."
      >
        {invites === null ? (
          <SettingItem name="Loading…" />
        ) : pending.length === 0 ? (
          <SettingItem name={<span className="text-muted-foreground">No open links</span>} />
        ) : (
          pending.map((inv) => (
            <LinkRow key={inv.id} invite={inv} onDelete={() => void act(() => api.adminDeleteInvite(inv.id), "Couldn't revoke")} />
          ))
        )}
      </SettingGroup>

      {old.length > 0 && (
        <SettingGroup heading={`Used and expired · ${old.length}`}>
          {showOld &&
            old.map((inv) => (
              <LinkRow key={inv.id} invite={inv} onDelete={() => void act(() => api.adminDeleteInvite(inv.id), "Couldn't remove")} />
            ))}
          <ActionRow onClick={() => setShowOld((v) => !v)}>
            <ChevronDown className={cx("h-4 w-4 transition-transform", showOld && "rotate-180")} />
            {showOld ? "Hide" : `Show ${old.length} older link${old.length === 1 ? "" : "s"}`}
          </ActionRow>
        </SettingGroup>
      )}

      {menu && (
        <ActionMenu
          at={menu.at}
          touch={mobile}
          title={menu.user.displayName}
          subtitle={`@${menu.user.username}`}
          sections={[
            ROLES.map((r) => ({
              label: r.label,
              icon: r.value === "admin" ? <ShieldCheck size={18} /> : <UserRound size={18} />,
              checked: menu.user.role === r.value,
              onClick: () => setRole(menu.user, r.value),
            })),
            [{ label: "Create recovery link", icon: <LifeBuoy size={18} />, onClick: () => void createRecovery(menu.user) }],
            menu.user.id === meId
              ? []
              : [
                  menu.user.disabled
                    ? { label: "Reactivate", icon: <UserCheck size={18} />, onClick: () => setDisabled(menu.user, false) }
                    : { label: "Deactivate…", icon: <UserX size={18} />, danger: true, onClick: () => setConfirmDeactivate(menu.user) },
                ],
          ]}
          onClose={() => setMenu(null)}
        />
      )}
      {confirmDeactivate && (
        <ConfirmDialog
          touch={mobile}
          title={`Deactivate ${confirmDeactivate.displayName}?`}
          message="They are signed out everywhere and can't sign in until you reactivate the account. Their notes and spaces stay."
          confirmLabel="Deactivate"
          onConfirm={() => {
            const u = confirmDeactivate;
            setConfirmDeactivate(null);
            setDisabled(u, true);
          }}
          onClose={() => setConfirmDeactivate(null)}
        />
      )}
    </SettingsPage>
  );
}

/** One account: picture, name with badges, details; the row opens its actions. */
function UserRow({ user: u, self, onOpen }: { user: AdminUser; self: boolean; onOpen: (el: HTMLElement) => void }) {
  const mobile = useIsMobileSettings();
  const details = [
    `@${u.username}`,
    `${u.passkeys} passkey${u.passkeys === 1 ? "" : "s"}`,
    u.lastSeenAt ? `active ${day(u.lastSeenAt)}` : `joined ${day(u.createdAt)}`,
  ].join(" · ");
  return (
    <button
      type="button"
      onClick={(e) => onOpen(e.currentTarget)}
      className={cx(
        "flex min-h-[60px] w-full items-center px-4 py-3 text-left outline-none transition-colors hover:bg-muted/60 focus-visible:bg-muted/60 active:bg-muted",
        mobile ? "gap-3" : "gap-3.5",
      )}
    >
      <span className={cx("shrink-0", u.disabled && "opacity-50 grayscale")}>
        <UserAvatar name={u.displayName} userId={u.id} avatar={u.avatar} size={mobile ? 40 : 34} />
      </span>
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="flex min-w-0 items-center gap-1.5">
          <span
            className={cx(
              "truncate leading-snug",
              mobile ? "text-[15px]" : "text-sm",
              u.disabled ? "text-muted-foreground line-through" : "text-foreground",
            )}
          >
            {u.displayName}
          </span>
          {self && <Badge>You</Badge>}
          {u.role === "admin" && <Badge accent>Admin</Badge>}
          {u.disabled && <Badge danger>Deactivated</Badge>}
        </span>
        <span className={cx("mt-0.5 truncate leading-snug text-muted-foreground", mobile ? "text-[13px]" : "text-xs")}>{details}</span>
      </span>
      <MoreHorizontal className="h-4 w-4 shrink-0 text-muted-foreground" />
    </button>
  );
}

/** An invite or recovery link with its state; open links can be revoked. */
function LinkRow({ invite: inv, onDelete }: { invite: AdminInvite; onDelete: () => void }) {
  const mobile = useIsMobileSettings();
  const recovery = inv.kind === "recovery";
  const title = recovery
    ? `Recovery for ${inv.user ?? "a deleted account"}`
    : `Invite · ${inv.role === "admin" ? "Admin" : "Member"}`;
  const detail =
    inv.status === "used"
      ? `Used${inv.usedBy ? ` by ${inv.usedBy}` : ""}${inv.usedAt ? ` on ${day(inv.usedAt)}` : ""}`
      : inv.status === "expired"
        ? `Expired ${day(inv.expiresAt)}`
        : `Valid until ${day(inv.expiresAt)}${inv.createdBy ? ` · by ${inv.createdBy}` : ""}`;
  const open = inv.status === "pending";
  return (
    <div className={cx("flex min-h-[56px] items-center px-4 py-2.5", mobile ? "gap-3" : "gap-3.5")}>
      <span
        className={cx(
          "flex h-8 w-8 shrink-0 items-center justify-center rounded-lg",
          open ? "bg-primary/12 text-primary" : "bg-muted text-muted-foreground",
        )}
      >
        {recovery ? <LifeBuoy className="h-4 w-4" /> : <Link2 className="h-4 w-4" />}
      </span>
      <span className="flex min-w-0 flex-1 flex-col">
        <span className={cx("truncate leading-snug", mobile ? "text-[15px]" : "text-sm", open ? "text-foreground" : "text-muted-foreground")}>
          {title}
        </span>
        <span className={cx("mt-0.5 truncate leading-snug text-muted-foreground", mobile ? "text-[13px]" : "text-xs")}>{detail}</span>
      </span>
      <IconButton label={open ? "Revoke" : "Remove from the list"} danger onClick={onDelete}>
        <X className="h-4 w-4" />
      </IconButton>
    </div>
  );
}

function Badge({ children, accent, danger }: { children: React.ReactNode; accent?: boolean; danger?: boolean }) {
  return (
    <span
      className={cx(
        "shrink-0 rounded-full px-1.5 py-px text-[10.5px] font-semibold",
        accent ? "bg-primary/15 text-primary" : danger ? "bg-red-500/12 text-red-600 dark:text-red-400" : "bg-muted text-muted-foreground",
      )}
    >
      {children}
    </span>
  );
}
