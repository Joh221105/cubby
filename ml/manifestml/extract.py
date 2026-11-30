"""Defensive extraction of untrusted repository tarballs.

Only regular files are written, always as new 0600 files, never through a
link, and never outside the destination. Nothing is executed or imported.
"""
import hashlib
import io
import os
import stat
import tarfile

MAX_MEMBERS = 6000
MAX_TOTAL = 60 << 20
MAX_FILE = 1 << 20  # bigger files are kept as empty placeholders
SKIP_DIRS = {".git", "node_modules", "__pycache__", ".venv", "venv", "site-packages"}
MAX_DEPTH = 20


class ExtractError(Exception):
    pass


def safe_parts(name):
    """The path components under the archive's top folder, or None to skip."""
    if "\\" in name or "\x00" in name or name.startswith("/"):
        return None
    parts = name.split("/")[1:]  # drop the <repo>-<sha> folder
    if parts and parts[-1] == "":
        parts = parts[:-1]
    if not parts or len(parts) > MAX_DEPTH:
        return None
    for part in parts:
        if part in ("", ".", "..") or len(part.encode("utf-8", "replace")) > 200:
            return None
        if any(ord(c) < 32 or ord(c) == 127 or 0xD800 <= ord(c) <= 0xDFFF for c in part):
            return None
        if part.lower() in SKIP_DIRS:
            return None
    return parts


def commit_sha(data):
    """The commit a GitHub tarball was made from (its global pax comment)."""
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as tar:
        tar.next()
        sha = tar.pax_headers.get("comment", "")
    if len(sha) != 40 or any(c not in "0123456789abcdef" for c in sha):
        raise ExtractError("tarball has no commit id")
    return sha


def extract(data, dest):
    """Writes the tarball's regular files under dest, which must not exist."""
    os.makedirs(dest, mode=0o700)  # fails if it exists
    counts = {"files": 0, "links_skipped": 0, "placeholders": 0, "collisions": 0}
    total = members = 0
    try:
        with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as tar:
            for m in tar:
                members += 1
                total += max(m.size, 0)
                if members > MAX_MEMBERS or total > MAX_TOTAL:
                    raise ExtractError("too many files or too big unpacked")
                if m.issym() or m.islnk():
                    counts["links_skipped"] += 1
                    continue
                parts = safe_parts(m.name)
                if parts is None or not m.isreg():
                    continue
                if m.size > MAX_FILE:
                    content = b""
                    counts["placeholders"] += 1
                else:
                    content = tar.extractfile(m).read(MAX_FILE + 1)
                if write_new(dest, parts, content):
                    counts["files"] += 1
                else:
                    counts["collisions"] += 1  # names differing only by case
    except (tarfile.TarError, EOFError, OSError, UnicodeError) as e:
        raise ExtractError(type(e).__name__)
    return counts


def write_new(root, parts, content):
    """Creates root/parts with content, refusing to follow or replace anything."""
    folder = root
    for part in parts[:-1]:
        folder = os.path.join(folder, part)
        try:
            os.mkdir(folder, 0o700)
        except FileExistsError:
            if not stat.S_ISDIR(os.lstat(folder).st_mode):
                return False
    try:
        fd = os.open(os.path.join(folder, parts[-1]),
                     os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    except (FileExistsError, IsADirectoryError):
        return False
    with os.fdopen(fd, "wb") as f:
        f.write(content)
    return True


def list_files(root):
    """Repo-relative paths of regular files, sorted; links are never followed."""
    out = []
    for folder, dirs, files in os.walk(root, followlinks=False):
        dirs[:] = [d for d in dirs if not os.path.islink(os.path.join(folder, d))]
        for name in files:
            path = os.path.join(folder, name)
            if stat.S_ISREG(os.lstat(path).st_mode):
                out.append(os.path.relpath(path, root).replace(os.sep, "/"))
    return sorted(out)


def tree_hash(root):
    """SHA-256 over every path and its content hash."""
    h = hashlib.sha256()
    for rel in list_files(root):
        with open(os.path.join(root, rel), "rb") as f:
            digest = hashlib.sha256(f.read()).hexdigest()
        h.update(("%s\0%s\n" % (rel, digest)).encode("utf-8"))
    return h.hexdigest()
