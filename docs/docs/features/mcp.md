# MCP for coding agents

Nexote has an [MCP](https://modelcontextprotocol.io/) server, so coding agents such as **opencode** or **Claude Code** can work with your notes: list your vaults, search, read notes, and create or extend notes and folders. A typical use: at the end of a session in your editor, ask the agent to save what you did as a note in a folder of a vault.

The agent acts as you, with your rights: it can write only where you are an owner or editor, and it sees only the spaces you are a member of.

## Set it up

1. Open **Settings › MCP** in the web app.
2. Enter a name for the token (for example "opencode on my laptop") and choose **Create**.
3. The dialog shows the token once, plus ready-made configuration for opencode and Claude Code. Copy what you need. Treat the token like a password.

The endpoint is `https://<your Nexote address>/api/mcp` (shown on the page). It works through the same address as the web app; the Android app's built-in engine has no MCP server.

### opencode

Add this to `~/.config/opencode/opencode.jsonc` (every project) or to `opencode.jsonc` at the root of a git repository (that project only; opencode reads project configuration only inside a git repository):

```jsonc
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "nexote": {
        "type": "remote",
        "url": "https://notes.example.com/api/mcp",
        "oauth": false,
        "protocol": "legacy",
        "headers": { "Authorization": "Bearer nxt_…" }
      }
    }
  }
}
```

`opencode mcp list` should then show `✓ nexote connected`. To keep the token out of the file, put it in an environment variable and write `"Bearer {env:NEXOTE_TOKEN}"`.

### Claude Code

```sh
claude mcp add --transport http nexote https://notes.example.com/api/mcp --header "Authorization: Bearer nxt_…"
```

## What the agent can do

| Tool | Does |
| --- | --- |
| `list_vaults` | Your vaults with their space and whether you may write there, plus `journal` (your daily notes). |
| `list_notes` | Folders and notes of a vault, or of one folder in it. |
| `search_notes` | Finds notes by title or content, in one vault or all of them. |
| `read_note` | A note's text and details, by id or by title. |
| `create_note` | A new note in a vault and folder (the folder is created if needed), with optional tags. A title heading is added unless the text starts with a heading. |
| `update_note` | Adds text at the end (default) or below the title, or replaces the text; can rename the note. Refused if the note changed since the agent read it, so nobody's edit is overwritten. |
| `create_folder` | A new folder. |

Vaults can be named by their name ("Notes") or id. Notes the agent writes are ordinary notes: they appear at once in the web app and on your phone, have history, and land in the trash if deleted.

## Tokens

Settings › MCP lists your tokens with when each was last used. **Revoke** cuts a client off at once. A token works only for the MCP endpoint: it can't sign in, change your account or reach the rest of the API. Deactivating an account stops its tokens too. Tokens are stored only as hashes, in `auth/tokens.json`.
