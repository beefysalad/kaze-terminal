#!/usr/bin/env python3
"""Throwaway spike for KT-9: can one Claude chat move between two accounts?

Run it by hand on a machine whose ~/.claude is signed in. It uses real accounts
and a few short prompts on each. It never opens a credential store and never
prints account details.

  spike.py setup    make the added account's folder, linked to ~/.claude
  spike.py login    sign in to the second account (Claude's own login page)
  spike.py links    risk 2, in throwaway folders; needs no login
  spike.py test     risks 1 and 3
  spike.py check    are both accounts still signed in, links intact (run again a day later)
  spike.py clean    sign the added account out and remove its folder
"""
import json
import os
import random
import shutil
import subprocess
import sys
import tempfile
from concurrent.futures import ThreadPoolExecutor

SHARED = ["projects", "settings.json", "CLAUDE.md", "skills", "agents", "commands", "plugins"]
HOME = os.path.expanduser("~")
MAIN = os.path.join(HOME, ".claude")
if sys.platform == "darwin":
    DATA = os.path.join(HOME, "Library", "Application Support", "kaze")
else:
    DATA = os.path.join(HOME, ".config", "kaze")
ROOT = os.path.join(DATA, "claude-accounts-spike")
ADDED = os.path.join(ROOT, "second")
BACKUP = os.path.join(ROOT, "settings-before-spike.json")
failed = False


def report(ok, what):
    global failed
    failed = failed or not ok
    print(("PASS  " if ok else "FAIL  ") + what, flush=True)
    return ok


def env(config_dir):
    """The shell's environment without anything that would pick another login."""
    drop = ("ANTHROPIC_", "CLAUDE", "KAZE_")
    e = {k: v for k, v in os.environ.items() if not k.startswith(drop)}
    if config_dir:
        e["CLAUDE_CONFIG_DIR"] = config_dir
    return e


def claude(config_dir, *args, cwd=None, timeout=240):
    return subprocess.run(["claude", *args], env=env(config_dir), cwd=cwd, timeout=timeout,
                          stdin=subprocess.DEVNULL, capture_output=True, text=True)


def link(source, dest):
    for name in SHARED:
        src, dst = os.path.join(source, name), os.path.join(dest, name)
        if os.path.lexists(dst):
            continue
        if os.path.exists(src):
            os.symlink(src, dst)
        else:
            print("skip  no " + name + " in the main folder")


def links_ok(source, dest, when):
    bad = [n for n in SHARED if os.path.exists(os.path.join(source, n))
           and not (os.path.islink(os.path.join(dest, n))
                    and os.path.samefile(os.path.join(dest, n), os.path.join(source, n)))]
    return report(not bad, "links intact " + when + (": broken " + ", ".join(bad) if bad else ""))


def status(config_dir):
    try:
        return json.loads(claude(config_dir, "auth", "status").stdout)
    except ValueError:
        return {}


def both_signed_in(when):
    a, b = status(None), status(ADDED)
    ok = report(bool(a.get("loggedIn")), "main account signed in " + when)
    ok = report(bool(b.get("loggedIn")), "second account signed in " + when) and ok
    if ok:
        who = lambda s: (s.get("email"), s.get("orgId"))
        if who(a) == (None, None):
            print("note  claude does not say which account is which; compare /status by eye")
        else:
            ok = report(who(a) != who(b), "they are two different accounts")
    return ok


def ask(config_dir, cwd, prompt, session=None):
    args = ["-p", prompt, "--output-format", "json", "--allowedTools", "Read"]
    if session:
        # In a terminal Claude asks before another account continues a chat;
        # with -p it refuses unless told so with this flag.
        args += ["--resume", session, "--allow-account-switch"]
    p = claude(config_dir, *args, cwd=cwd)
    try:
        out = json.loads(p.stdout)
    except ValueError:
        said = (p.stderr or p.stdout).strip()[:400]
        return "", None, said or "exit %d with no output" % p.returncode
    text = out.get("result") or ""
    bad = p.returncode != 0 or out.get("is_error")
    return text, out.get("session_id"), (text or p.stderr.strip() or "exit %d" % p.returncode)[:400] if bad else ""


def setup():
    os.makedirs(ADDED, mode=0o700, exist_ok=True)
    settings = os.path.join(MAIN, "settings.json")
    if os.path.exists(settings) and not os.path.exists(BACKUP):
        shutil.copy2(settings, BACKUP)
    link(MAIN, ADDED)
    links_ok(MAIN, ADDED, "after setup")


def login():
    subprocess.run(["claude", "auth", "login"], env=env(ADDED))
    both_signed_in("after the second login")
    links_ok(MAIN, ADDED, "after the second login")


def links():
    with tempfile.TemporaryDirectory(prefix="kaze links ") as t:
        main, added, market = (os.path.join(t, n) for n in ("main", "added", "market"))
        for n in SHARED:
            if "." not in n:
                os.makedirs(os.path.join(main, n))
        os.makedirs(added)
        files = {
            main + "/settings.json": "{}", main + "/CLAUDE.md": "hi",
            market + "/.claude-plugin/marketplace.json": json.dumps({
                "name": "spike", "owner": {"name": "spike"},
                "plugins": [{"name": "p", "source": "./p", "description": "spike"}]}),
            market + "/p/.claude-plugin/plugin.json": '{"name":"p","version":"1.0.0","description":"spike"}',
            market + "/p/commands/hello.md": "hello",
        }
        for path, text in files.items():
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "w") as f:
                f.write(text)
        link(main, added)
        for args in (["marketplace", "add", market], ["install", "p@spike"], ["disable", "p@spike"],
                     ["enable", "p@spike"]):
            p = claude(added, "plugin", *args)
            report(p.returncode == 0, "plugin " + args[0] + " on the added account")
            links_ok(main, added, "after plugin " + args[0])
        with open(main + "/settings.json") as f:
            on = json.load(f).get("enabledPlugins", {}).get("p@spike")
        report(on is True, "the main folder's settings have the change")
        report("p@spike" in claude(main, "plugin", "list").stdout, "the main account sees the plugin")


def test():
    if not both_signed_in("before the test"):
        return
    with tempfile.TemporaryDirectory(prefix="kaze spike ") as cwd:
        words = ["kaze%05d" % random.randrange(100000) for _ in range(2)]
        note = os.path.join(cwd, "note.txt")

        def write(word):
            with open(note, "w") as f:
                f.write("The code word is " + word + "\n")

        # Risk 1. The words are only ever in a file, so an answer proves the
        # chat's history, tool results included, reached the other account.
        write(words[0])
        _, sid, err = ask(None, cwd, "Read note.txt and remember its code word. Reply only: ok")
        if not report(bool(sid) and not err, "main starts a chat" + (": " + err if err else "")):
            return
        write(words[1])
        text, sid2, err = ask(ADDED, cwd, "What was the code word before? Answer it first. Then read note.txt "
                              "again, it has a new code word, and remember that too.", sid)
        if not report(words[0] in text and not err, "second account continues it" + (": " + (err or text[:200]) if err or words[0] not in text else "")):
            return
        report(sid2 == sid, "the chat keeps its id")
        os.remove(note)
        text, _, err = ask(None, cwd, "List both code words. Do not read any file.", sid)
        report(all(w in text for w in words) and not err,
               "main continues it again" + (": " + err if err else ""))

        # Risk 3.
        with ThreadPoolExecutor(2) as pool:
            for n in range(1, 4):
                runs = [pool.submit(ask, d, cwd, "Reply only: ready") for d in (None, ADDED)]
                got = [r.result() for r in runs]
                report(all("ready" in t.lower() and not e for t, _, e in got),
                       "both answer at the same time, round %d" % n + "".join(": " + e for _, _, e in got if e))
    both_signed_in("after the test")
    links_ok(MAIN, ADDED, "after the test")


def check():
    if both_signed_in("now"):
        with tempfile.TemporaryDirectory(prefix="kaze spike ") as cwd:
            for name, d in (("main", None), ("second", ADDED)):
                text, _, err = ask(d, cwd, "Reply only: ready")
                report("ready" in text.lower() and not err, name + " account answers" + (": " + err if err else ""))
    links_ok(MAIN, ADDED, "now")


def clean():
    if not os.path.isdir(ADDED) or os.path.islink(ADDED):
        print("nothing to clean")
        return
    if status(ADDED).get("loggedIn"):
        claude(ADDED, "auth", "logout")
        if not report(not status(ADDED).get("loggedIn"), "second account signed out"):
            return
    for name in SHARED:  # links first, so nothing below can reach ~/.claude
        path = os.path.join(ADDED, name)
        if os.path.islink(path):
            os.unlink(path)
        elif os.path.lexists(path):
            report(False, name + " is no longer a link; look at it before deleting " + ADDED)
            return
    shutil.rmtree(ADDED)  # does not follow links
    report(bool(status(None).get("loggedIn")), "main account still signed in")
    print("note  settings from before the spike are in " + BACKUP)


if __name__ == "__main__":
    steps = {f.__name__: f for f in (setup, login, links, test, check, clean)}
    if len(sys.argv) != 2 or sys.argv[1] not in steps:
        sys.exit(__doc__)
    if not shutil.which("claude"):
        sys.exit("claude is not on PATH")
    steps[sys.argv[1]]()
    sys.exit(1 if failed else 0)
