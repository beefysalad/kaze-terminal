# Claude accounts spike (KT-9)

Throwaway; not product code. It tests the risks in
`docs/superpowers/specs/2026-12-26-claude-accounts-design.md` before any UI work. `spike.py` lists its steps.

| Risk | Result |
|---|---|
| 1. A chat continues on the other account and back | Holds on macOS 26.6.2, Claude 2.1.358: main, second and main again answered in one chat with the same id. `claude -p` refuses a chat from another account unless given `--allow-account-switch`; in a terminal Claude asks instead, and that question has not been seen yet |
| 2. Links survive setting and plugin changes | Holds on Linux, Claude 2.1.358: adding a marketplace, installing, disabling, enabling and uninstalling a plugin wrote through the links, as did signing out. `/config` inside a running Claude is not tested. The plugin steps also hold on macOS |
| 3. Both accounts run at the same time | Holds on macOS: three rounds of both answering at once, both still signed in after. Not yet checked a day later. Claude's docs say each `CLAUDE_CONFIG_DIR` has its own login, on macOS in its own Keychain entry |
| 4. Windows links without administrator rights | Not run. Microsoft's docs: a symbolic link needs Developer Mode or an elevated process |

Found on the way:

- `claude auth status` prints `configDirectory`, a supported way to see which folder a Claude uses.
- An added account's MCP servers go to its own `.claude.json`, so the main account does not see them.
- A shared item missing from `~/.claude` has nothing to link to. The real setup has to decide what to do then.
