"""Content rules that drop spam and malware-lure repositories.

The rules read only files and apply to every framework alike. Nothing is
matched by account or repository name, and no matched repo is recorded: the
sample log keeps counts per rule.
"""
import re

from . import labels

_LURE = re.compile(
    r"\b(aim ?bot|wall ?hack|triggerbot|esp|mod menu|game trainer|cheats?|cheat engine|hack tool|spoofer|key ?gen|"
    r"cracked|crack|unlocker|activator|dll injector|script executor|free (?:robux|v-?bucks|diamonds))\b", re.I)
# A token or account tool for a named game or streaming service.
_ACCOUNTS = re.compile(
    r"\b(free ?fire|garena|roblox|pubg|fortnite|valorant|minecraft|steam|discord|netflix|spotify)\b[^\n]{0,40}"
    r"\b(token|account|gift ?card|nitro|coins?) (generator|checker|grabber|cracker)\b", re.I)


def fake_activity(t):
    """A workflow that commits to a stamp file to make the repo look active."""
    for f in t.files:
        if not re.match(r"^\.github/workflows/[^/]+\.ya?ml$", f):
            continue
        text = t.text(f, 60000)
        commits = re.search(r"createOrUpdateFileContents|git\s+push", text)
        if commits and "Math.random" in text and re.search(r"stamp|contents:\s*write", text):
            return True
    return False


def lure(t):
    """A README whose title or first lines offer cheats, cracks, or generators."""
    path = labels.readme_path(t)
    if not path:
        return False
    text = t.text(path, 200_000)
    prose = re.sub(r"!\[[^\]]*\]\([^)]*\)|https?://\S+|<[^>]+>", " ", text)
    title = next((line for line in prose.splitlines() if re.match(r"^\s*#\s+\S", line)), "")
    return bool(_LURE.search(title) or _ACCOUNTS.search(title)) or len(_LURE.findall(prose[:600])) >= 2


RULES = {"fake activity workflow": fake_activity, "cheat or crack lure": lure}


def matched(t):
    """The name of the first rule a repo matches, or None."""
    for name, rule in RULES.items():
        if rule(t):
            return name
    return None
