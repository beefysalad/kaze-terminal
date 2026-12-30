# Codex usage in Kaze

The owner picked D in [the mockup](../../design/codex-usage-mockup.html).
In an agent tab, put its logo before the existing 5H, WK and CTX meters and
the other logo after them. Hover either for that agent's limits and resets.
Label the other session's context separately. Keep clicks going to Agents
settings. On a narrow bar, drop the second logo before dropping readings.
Shell tabs keep the existing Claude account display.

Use the existing Codex hook's session ID and transcript path. Read only
usage events from a bounded tail under the local Codex sessions directory,
off the UI thread. No credentials, network requests, session search or new
persistent state. Missing values stay absent. Respect the usage toggle,
Claude account separation, session changes and reset times.
