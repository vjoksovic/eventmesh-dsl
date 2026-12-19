"""Close issues referenced by a pull request merged into develop.

GitHub only honors PR closing keywords automatically for the default branch.
This runs on a push to develop and finds the PR that produced that push.
"""

from __future__ import annotations

import json
import os
import re
from pathlib import Path
from urllib.request import Request, urlopen


CLOSING_REFERENCE = re.compile(
    r"\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?)\s+#([1-9]\d*)\b",
    re.IGNORECASE,
)


def referenced_issues(body: str) -> set[int]:
    """Find same-repository issue numbers named by GitHub closing keywords."""
    return {int(number) for number in CLOSING_REFERENCE.findall(body)}


def process_push(event: dict, api) -> list[int]:
    """Close open issues for the PR whose merge commit is this develop push."""
    if event["ref"] != "refs/heads/develop":
        return []

    repository = event["repository"]["full_name"]
    merge_sha = event["after"]
    pulls = api("GET", f"/repos/{repository}/commits/{merge_sha}/pulls")
    closed = []

    for pull in pulls:
        if (
            not pull["merged_at"]
            or pull["base"]["ref"] != "develop"
            or pull["merge_commit_sha"] != merge_sha
        ):
            continue

        for number in sorted(referenced_issues(pull["body"] or "")):
            path = f"/repos/{repository}/issues/{number}"
            issue = api("GET", path)
            if issue["state"] == "open" and "pull_request" not in issue:
                api("PATCH", path, {"state": "closed"})
                closed.append(number)

    return closed


def github_api(token: str):
    def request(method: str, path: str, payload: dict | None = None):
        data = json.dumps(payload).encode() if payload is not None else None
        req = Request(
            f"https://api.github.com{path}",
            data=data,
            method=method,
            headers={
                "Accept": "application/vnd.github+json",
                "Authorization": f"Bearer {token}",
                "X-GitHub-Api-Version": "2022-11-28",
            },
        )
        with urlopen(req) as response:
            return json.load(response)

    return request


if __name__ == "__main__":
    payload = json.loads(Path(os.environ["GITHUB_EVENT_PATH"]).read_text())
    closed = process_push(payload, github_api(os.environ["GITHUB_TOKEN"]))
    print(f"Closed issues: {', '.join(f'#{number}' for number in closed) or 'none'}")
