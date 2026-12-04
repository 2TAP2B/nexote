"use client";

import { Download, Pencil, Trash2, Upload } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { api, isCollectionsVault } from "@/lib/api";
import type { CollectionMeta, VaultMeta } from "@/lib/api";
import { useNotes } from "@/lib/notes-context";
import { useCanEdit } from "@/components/useCanEdit";
import { IconPicker } from "./IconPicker";
import {
  Button,
  Dropdown,
  IconButton,
  SettingGroup,
  SettingItem,
  SettingRow,
  SettingsPage,
  StatusText,
  TextInput,
  ToggleSetting,
  cx,
  errorText,
  useIsMobileSettings,
  type Status,
} from "./ui";

export function VaultSettings() {
  const { vaults, createVault, activeSpace } = useNotes();
  const [newName, setNewName] = useState("");
  const [newIcon, setNewIcon] = useState("Database");
  const canEdit = useCanEdit().canChangeVaults();
  const regular = vaults.filter((v) => !isCollectionsVault(v));

  const create = async () => {
    const name = newName.trim();
    if (!name) return;
    await createVault(name, newIcon);
    setNewName("");
    setNewIcon("Database");
  };

  return (
    <SettingsPage title="Vaults">
      <SettingGroup
        heading={activeSpace ? `Vaults in “${activeSpace.name}”` : "Your vaults"}
        description={
          activeSpace?.sharedBy
            ? `${activeSpace.sharedBy} shared this space with your account. Its vaults are created and renamed on the server; this device syncs them.`
            : canEdit
              ? "Each vault is its own folder of notes. Click a vault to switch to it. Other spaces have their own vaults."
              : "You can view this space's vaults; only its editors and owners change them."
        }
      >
        {regular.map((vault) => (
          <VaultRow key={vault.id} vault={vault} onlyVault={regular.length === 1} />
        ))}
      </SettingGroup>

      {canEdit && <SettingGroup heading="New vault">
        <SettingRow>
          <IconPicker value={newIcon} onChange={setNewIcon} label="Icon for the new vault" />
          <TextInput
            value={newName}
            onChange={setNewName}
            onEnter={() => void create()}
            placeholder="Vault name"
            label="Vault name"
            className="flex-1"
          />
          <Button variant="cta" disabled={!newName.trim()} onClick={() => void create()}>
            Create
          </Button>
        </SettingRow>
      </SettingGroup>}

      {regular.length > 0 && <TransferGroup vaults={regular} />}

      <CollectionVisibility />
    </SettingsPage>
  );
}

/** Export a vault as a ZIP, or add the notes of a ZIP to one. */
function TransferGroup({ vaults }: { vaults: VaultMeta[] }) {
  const { activeVault, refreshVaultTree } = useNotes();
  const [vaultId, setVaultId] = useState(
    () => vaults.find((v) => v.id === activeVault?.id)?.id ?? vaults[0].id,
  );
  const [status, setStatus] = useState<Status | null>(null);
  const [busy, setBusy] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);
  const vault = vaults.find((v) => v.id === vaultId) ?? vaults[0];
  const canImport = vault.role !== "viewer";
  const mobile = useIsMobileSettings();

  const runImport = async (file: File) => {
    setBusy(true);
    setStatus({ tone: "info", text: `Importing ${file.name}…` });
    try {
      const r = await api.importNotes(vault.id, file);
      const parts = [`${r.imported} note${r.imported === 1 ? "" : "s"}`];
      if (r.attachments) parts.push(`${r.attachments} attachment${r.attachments === 1 ? "" : "s"}`);
      setStatus({
        tone: r.imported ? "ok" : "info",
        text: `Imported ${parts.join(" and ")} into “${vault.name}”${r.skipped ? ` (${r.skipped} skipped)` : ""}.`,
      });
      void refreshVaultTree(vault.id);
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't import the archive") });
    } finally {
      setBusy(false);
    }
  };

  return (
    <SettingGroup
      heading="Import and export"
      description={status ? <StatusText status={status} /> : "Notes travel as a ZIP of Markdown files with their frontmatter, in their folders, with attachments in attachments/. Other Markdown apps read it too."}
    >
      {vaults.length > 1 && (
        <SettingItem name="Vault">
          <Dropdown
            label="Vault to export or import into"
            value={vault.id}
            options={vaults.map((v) => ({ value: v.id, label: v.name }))}
            onChange={(id) => {
              setVaultId(id);
              setStatus(null);
            }}
          />
        </SettingItem>
      )}
      <SettingItem name="Export" description={`Downloads “${vault.name}” as a ZIP.`}>
        <a
          href={api.exportVaultUrl(vault.id)}
          download
          className={cx(
            "inline-flex shrink-0 items-center justify-center gap-1.5 whitespace-nowrap border border-border bg-background font-medium text-foreground transition-colors hover:bg-muted",
            mobile ? "h-10 rounded-lg px-4 text-[15px]" : "h-8 rounded-md px-3 text-[13px]",
          )}
        >
          <Download className="h-4 w-4" />
          Export
        </a>
      </SettingItem>
      {canImport && (
        <SettingItem
          name="Import"
          description="Adds the notes of a ZIP (a Nexote export or any folder of .md files). Nothing is replaced or deleted."
        >
          <input
            ref={fileRef}
            type="file"
            accept=".zip,application/zip"
            className="hidden"
            onChange={(e) => {
              const file = e.target.files?.[0];
              e.target.value = "";
              if (file) void runImport(file);
            }}
          />
          <Button disabled={busy} onClick={() => fileRef.current?.click()}>
            <Upload className="h-4 w-4" />
            {busy ? "Importing…" : "Import ZIP"}
          </Button>
        </SettingItem>
      )}
    </SettingGroup>
  );
}

function VaultRow({ vault, onlyVault }: { vault: VaultMeta; onlyVault: boolean }) {
  const { activeVault, switchVault, renameVault, deleteVault, setVaultIcon } = useNotes();
  // Editors rename and restyle vaults; deleting one (and its notes) is the owners' call.
  const canEdit = useCanEdit().canChangeVaults(vault.spaceId);
  const canDelete = vault.role === "owner" && !onlyVault;
  const [renaming, setRenaming] = useState(false);
  const [draft, setDraft] = useState("");
  // Escape cancels the rename; the blur that follows must not save it.
  const cancelRef = useRef(false);
  const active = vault.id === activeVault?.id;

  const startRename = () => {
    setDraft(vault.name);
    setRenaming(true);
  };
  const finishRename = () => {
    const name = draft.trim();
    const cancelled = cancelRef.current;
    cancelRef.current = false;
    setRenaming(false);
    if (!cancelled && name && name !== vault.name) void renameVault(vault.id, name);
  };

  return (
    <SettingItem
      leading={
        canEdit ? (
          <IconPicker
            value={vault.icon ?? "Database"}
            onChange={(icon) => void setVaultIcon(vault.id, icon)}
            label={`Icon for ${vault.name}`}
          />
        ) : undefined
      }
      name={
        renaming ? (
          <TextInput
            autoFocus
            full
            value={draft}
            onChange={setDraft}
            onCommit={finishRename}
            onEscape={() => {
              cancelRef.current = true;
            }}
            label={`New name for ${vault.name}`}
          />
        ) : (
          vault.name
        )
      }
      description={active && !renaming ? "Active vault" : undefined}
      onClick={renaming || active ? undefined : () => switchVault(vault.id)}
    >
      {canEdit && !renaming && (
        <IconButton label={`Rename ${vault.name}`} onClick={startRename}>
          <Pencil size={15} />
        </IconButton>
      )}
      {canDelete && !renaming && (
        <IconButton
          label={`Delete ${vault.name}`}
          danger
          onClick={() => {
            if (confirm(`Delete the vault "${vault.name}" and all its notes?`)) void deleteVault(vault.id);
          }}
        >
          <Trash2 size={15} />
        </IconButton>
      )}
    </SettingItem>
  );
}

function CollectionVisibility() {
  const { listCollections, activeSpaceId } = useNotes();
  const [collections, setCollections] = useState<CollectionMeta[] | null>(null);

  const reload = () =>
    listCollections()
      .then(setCollections)
      .catch(() => setCollections((c) => c ?? []));

  // Collections belong to the active space: reload when it changes.
  useEffect(() => {
    void reload();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeSpaceId]);

  const setVisible = (col: CollectionMeta, visible: boolean) => {
    if (!activeSpaceId) return;
    // Flip right away; the reload settles it (and undoes a failed change).
    setCollections((cs) => cs?.map((c) => (c.id === col.id ? { ...c, hidden: !visible } : c)) ?? cs);
    void api
      .setCollectionHidden(activeSpaceId, col.id, !visible)
      .catch(() => {})
      .finally(() => void reload());
  };

  return (
    <SettingGroup
      heading="Collections"
      description="A hidden collection disappears from the app. Its notes stay on disk."
    >
      {collections === null ? (
        <SettingRow>
          <span className="text-sm text-muted-foreground">Loading…</span>
        </SettingRow>
      ) : collections.length === 0 ? (
        <SettingRow>
          <span className="text-sm text-muted-foreground">No collections yet.</span>
        </SettingRow>
      ) : (
        collections.map((col) => (
          <ToggleSetting
            key={col.id}
            name={col.name}
            description={col.builtIn ? "Built-in" : undefined}
            checked={!col.hidden}
            onChange={(visible) => setVisible(col, visible)}
          />
        ))
      )}
    </SettingGroup>
  );
}
