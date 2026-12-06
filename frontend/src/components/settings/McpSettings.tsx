"use client";

import { Check, Copy, KeyRound } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import { ConfirmDialog, ResponsiveDialog } from "@/components/ResponsiveDialog";
import { api, type ApiToken } from "@/lib/api";
import { copyText } from "@/lib/clipboard";
import { timeAgo } from "@/lib/time-ago";
import {
  Button,
  SettingGroup,
  SettingItem,
  SettingsPage,
  StatusText,
  TextInput,
  errorText,
  useIsMobileSettings,
  type Status,
} from "./ui";

const dateFormat: Intl.DateTimeFormatOptions = { year: "numeric", month: "short", day: "numeric" };
const day = (iso: string) => new Date(iso).toLocaleDateString(undefined, dateFormat);

/** The MCP endpoint of this server, as the browser reaches it. */
const endpoint = () => (typeof window === "undefined" ? "/api/mcp" : `${window.location.origin}/api/mcp`);

/** opencode's config entry (opencode.jsonc, `mcp.servers`). */
function opencodeConfig(url: string, token: string): string {
  return JSON.stringify(
    {
      $schema: "https://opencode.ai/config.json",
      mcp: {
        servers: {
          nexote: {
            type: "remote",
            url,
            oauth: false,
            protocol: "legacy",
            headers: { Authorization: `Bearer ${token}` },
          },
        },
      },
    },
    null,
    2,
  );
}

/** Claude Code's command line for the same server. */
const claudeCommand = (url: string, token: string) =>
  `claude mcp add --transport http nexote ${url} --header "Authorization: Bearer ${token}"`;

/** Server build: API tokens for MCP clients (opencode, Claude Code, …) that
 *  read and write notes as this account, through /api/mcp only. */
export function McpSettings() {
  const touch = useIsMobileSettings();
  const [tokens, setTokens] = useState<ApiToken[] | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [name, setName] = useState("");
  const [created, setCreated] = useState<{ token: string; name: string } | null>(null);
  const [revoking, setRevoking] = useState<ApiToken | null>(null);
  const url = endpoint();

  const load = useCallback(async () => {
    try {
      setTokens((await api.listApiTokens()).tokens);
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't load the tokens") });
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const create = async () => {
    setStatus(null);
    try {
      const res = await api.createApiToken(name.trim() || "opencode");
      setCreated({ token: res.token, name: res.record.name });
      setName("");
      await load();
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't create the token") });
    }
  };

  const revoke = async (t: ApiToken) => {
    setStatus(null);
    try {
      await api.removeApiToken(t.id);
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't revoke the token") });
    }
    await load();
  };

  return (
    <SettingsPage title="MCP">
      {status && (
        <p className="mt-4 px-1 text-sm">
          <StatusText status={status} />
        </p>
      )}

      <SettingGroup
        heading="MCP server"
        description="Coding agents such as opencode or Claude Code can read and write your notes through MCP: list your vaults, search, read notes, and create or extend notes and folders — for example to save the results of a session in a vault. They act as you, with your rights in each space."
      >
        <SettingItem name="Endpoint" description={<code className="break-all">{url}</code>}>
          <CopyButton text={url} label="Copy" />
        </SettingItem>
      </SettingGroup>

      <SettingGroup
        heading="API tokens"
        description="A client needs a token. Each token works only for MCP, not for signing in; revoke one to cut its client off."
      >
        <SettingItem name="New token" description="Name it after the client or computer, e.g. “opencode on my laptop”.">
          <TextInput value={name} onChange={setName} onEnter={() => void create()} placeholder="opencode" label="Token name" />
          <Button variant="cta" onClick={() => void create()}>
            <KeyRound className="h-4 w-4" />
            Create
          </Button>
        </SettingItem>
        {tokens === null ? (
          <SettingItem name="Loading…" />
        ) : tokens.length === 0 ? (
          <SettingItem name="No tokens yet" />
        ) : (
          tokens.map((t) => (
            <SettingItem
              key={t.id}
              name={t.name}
              description={[`created ${day(t.createdAt)}`, t.lastUsedAt ? `last used ${timeAgo(t.lastUsedAt)}` : "not used yet"].join(" · ")}
            >
              <Button variant="danger" onClick={() => setRevoking(t)}>
                Revoke
              </Button>
            </SettingItem>
          ))
        )}
      </SettingGroup>

      {created && (
        <ResponsiveDialog touch={touch} title={`Token “${created.name}”`} onClose={() => setCreated(null)}>
          <div className="flex flex-col gap-3 text-sm">
            <p className="text-muted-foreground">
              Copy it now: it is shown only once. Keep it like a password.
            </p>
            <Snippet text={created.token} />
            <p className="font-medium">
              opencode — add to <code>~/.config/opencode/opencode.jsonc</code> (every project) or to <code>opencode.jsonc</code> at a git repository&apos;s root:
            </p>
            <Snippet text={opencodeConfig(url, created.token)} />
            <p className="font-medium">Claude Code:</p>
            <Snippet text={claudeCommand(url, created.token)} />
            <p className="text-muted-foreground">
              Then ask the agent, for example: “Save a summary of what we did as a note in the folder Projects/Website of my Notes vault.”
            </p>
          </div>
        </ResponsiveDialog>
      )}
      {revoking && (
        <ConfirmDialog
          touch={touch}
          title={`Revoke “${revoking.name}”?`}
          message="Clients using this token can no longer reach your notes."
          confirmLabel="Revoke"
          onConfirm={() => void revoke(revoking)}
          onClose={() => setRevoking(null)}
        />
      )}
    </SettingsPage>
  );
}

function CopyButton({ text, label }: { text: string; label: string }) {
  const [done, setDone] = useState(false);
  return (
    <Button
      onClick={() =>
        void copyText(text).then(() => {
          setDone(true);
          window.setTimeout(() => setDone(false), 1500);
        })
      }
    >
      {done ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
      {done ? "Copied" : label}
    </Button>
  );
}

function Snippet({ text }: { text: string }) {
  return (
    <div className="flex items-start gap-2">
      <pre className="min-w-0 flex-1 overflow-x-auto whitespace-pre rounded-md border border-border bg-muted/50 p-2.5 font-mono text-xs">
        {text}
      </pre>
      <CopyButton text={text} label="Copy" />
    </div>
  );
}
