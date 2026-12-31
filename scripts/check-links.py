#!/usr/bin/env python3
"""Checks that every relative link in the Markdown files points at something that is there.

Run by `make lint`. Links to other sites, and to a heading on the same page, are not checked.
"""
import os
import re
import subprocess
import sys
from urllib.parse import unquote

# standards.md is a copy that isn't edited here, and it names a file of the repository it came from.
ELSEWHERE = {("standards.md", "features.md")}

FENCE = re.compile(r"^ *(```|~~~).*?^ *\1", re.MULTILINE | re.DOTALL)
CODE = re.compile(r"`[^`\n]*`")
# [words](target) and, at the start of a line, [name]: target
LINK = re.compile(r"\]\(\s*<?([^)\s>]+)|^ {0,3}\[[^\]]+\]:\s*<?([^\s>]+)", re.MULTILINE)


def links(text):
    """The targets of the links in a page, ignoring what is shown as code."""
    text = CODE.sub("code", FENCE.sub("", text))
    return [a or b for a, b in LINK.findall(text)]


def main():
    os.chdir(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
    listed = subprocess.check_output(["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "*.md"])
    broken = []
    for page in filter(None, listed.decode().split("\0")):
        if not os.path.exists(page):  # deleted, and not yet committed
            continue
        with open(page, encoding="utf-8") as f:
            text = f.read()
        for target in links(text):
            if re.match(r"[a-z][a-z0-9+.-]*:|#|//", target, re.IGNORECASE) or (page, target) in ELSEWHERE:
                continue
            path = unquote(target.split("#")[0].split("?")[0])
            start = "." if path.startswith("/") else os.path.dirname(page) or "."
            if not os.path.exists(os.path.join(start, path.lstrip("/"))):
                broken.append(f"{page}: {target}")
    if broken:
        print("Links to things that aren't there:", *broken, sep="\n  ")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
