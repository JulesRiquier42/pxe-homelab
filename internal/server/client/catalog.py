"""Offline search and grouping for the graphical boot client."""
import re
import unicodedata


def compatible(release, platform):
    if platform == "pi5":
        return release["arch"] == "arm64" and release.get("format") == "raw-xz"
    return release["arch"] == platform and release.get("format") != "raw-xz"


def normalized(text):
    return "".join(c for c in unicodedata.normalize("NFKD", text.casefold())
                   if not unicodedata.combining(c))


def version_key(release):
    # Compare numeric components numerically, ignoring the cached build suffix.
    return tuple(map(int, re.findall(r"\d+", release["version"].split(" [")[0])))


def groups(releases, platform, query="", architecture="compatible", availability="all"):
    terms = normalized(query).split()
    results = {}
    for item in releases:
        if architecture == "compatible":
            if not compatible(item, platform):
                continue
        elif architecture != "all" and architecture != item["arch"]:
            continue
        if availability == "local" and not item["local"]:
            continue
        if availability == "remote" and item["local"]:
            continue
        aliases = {"amd64": "x86_64 x64", "arm64": "aarch64"}.get(item["arch"], "")
        name = " ".join((item["name"], item["os"], item["version"], item["arch"], aliases))
        if item["os"].startswith("ubuntu") and re.match(r"^\d[02468]\.04(?:\D|$)", item["version"]):
            name += " LTS"
        if item["os"] == "ubuntu-pi":
            name += " Ubuntu Server for Pi"
        haystack = normalized(name)
        if not all(term in haystack for term in terms):
            continue
        results.setdefault((item["os"], item["arch"]), []).append(item)
    for versions in results.values():
        versions.sort(key=version_key, reverse=True)
    return results
