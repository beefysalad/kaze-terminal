## What's changed

- On macOS, move a tab to your other Claude account and carry on with the same chat. Pick the account in the status bar or press Cmd+Shift+U. Add accounts in Settings, Agents.
- If Claude is working, the switch waits until it is done. If you have unsent text, Kaze leaves the tab alone. Other tabs stay on their own account.
- Chats, settings, skills and plugins are shared between accounts. Only the login is separate, and Kaze never reads or copies it.
- Two new optional Claude Code hooks tell Kaze when a reply is stopped, by you or by a usage limit, so the tab no longer looks busy. Add them in Settings, Agents. They need Claude Code 2.1.335 or later.
- When a helper agent is stopped before it finishes, the agent that started it is told so, instead of hearing that it finished.

## Download

| | File |
|---|---|
| macOS 13 or newer (Apple Silicon and Intel) | `Kaze-macOS.zip` |
| Windows 10 or 11 (most PCs) | `Kaze-Windows-x64.zip` |
| Windows on ARM | `Kaze-Windows-arm64.zip` |

## Opening it the first time

Kaze isn't signed by Apple or Microsoft yet, so both warn you the first time.

**macOS:** unzip, then drag **Kaze** into Applications and open it. macOS says it can't verify the app: click **Done**, open **System Settings › Privacy & Security**, scroll down and click **Open Anyway** next to Kaze. You only do this once. (Or, in Terminal: `xattr -dr com.apple.quarantine /Applications/Kaze.app`.)

**Windows:** unzip and run `kaze.exe`. If SmartScreen says "Windows protected your PC", click **More info**, then **Run anyway**. If Smart App Control is on, it may block unsigned apps with no way past it; building from source works then.

Build from source instead: see the [README](https://github.com/beefysalad/kaze-terminal#build-and-run-from-a-clone).
