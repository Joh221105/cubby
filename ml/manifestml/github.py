"""Unauthenticated, rate-limited access to public GitHub data.

No token, login, netrc, or cookie is ever used, and the User-Agent is generic.
"""
import json
import time
import urllib.error
import urllib.parse
import urllib.request

USER_AGENT = "dataset-sampler/1.0"
SEARCH_INTERVAL = 6.6  # the unauthenticated search limit is 10 a minute
CODELOAD_INTERVAL = 0.7


class FetchError(Exception):
    pass


# An empty ProxyHandler default is kept; no auth handlers are installed.
_opener = urllib.request.build_opener()
_last = {}


def _wait(kind, interval):
    delay = _last.get(kind, 0) + interval - time.monotonic()
    if delay > 0:
        time.sleep(delay)
    _last[kind] = time.monotonic()


def _open(url, timeout):
    req = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    return _opener.open(req, timeout=timeout)


def search(query, page, per_page=100):
    """One page of repository search results, and the total count."""
    params = {"q": query, "per_page": per_page, "page": page, "sort": "updated"}
    url = "https://api.github.com/search/repositories?" + urllib.parse.urlencode(params)
    for attempt in range(3):
        _wait("search", SEARCH_INTERVAL)
        try:
            with _open(url, 30) as resp:
                body = json.loads(resp.read())
                return body["items"], body["total_count"]
        except urllib.error.HTTPError as e:
            if e.code in (403, 429) and attempt < 2:
                time.sleep(61)
                continue
            raise FetchError("search: HTTP %d" % e.code)
        except (urllib.error.URLError, OSError, ValueError) as e:
            if attempt == 2:
                raise FetchError("search: %s" % type(e).__name__)
    raise FetchError("search: retries exhausted")


def download_tarball(full_name, ref, max_bytes):
    """The repository's tar.gz at ref, refusing anything over max_bytes.

    Returns (data, bytes_downloaded); data is None when it was too big.
    """
    owner, _, name = full_name.partition("/")
    url = "https://codeload.github.com/%s/%s/tar.gz/%s" % tuple(
        urllib.parse.quote(part, safe="") for part in (owner, name, ref))
    _wait("codeload", CODELOAD_INTERVAL)
    try:
        with _open(url, 30) as resp:
            chunks, total = [], 0
            deadline = time.monotonic() + 60
            while True:
                chunk = resp.read(65536)
                if not chunk:
                    return b"".join(chunks), total
                chunks.append(chunk)
                total += len(chunk)
                if total > max_bytes or time.monotonic() > deadline:
                    return None, total
    except urllib.error.HTTPError as e:
        if e.code in (403, 429):
            time.sleep(30)
        raise FetchError("codeload: HTTP %d" % e.code)
    except (urllib.error.URLError, OSError) as e:
        raise FetchError("codeload: %s" % type(e).__name__)
