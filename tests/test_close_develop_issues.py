from scripts.close_develop_issues import process_push, referenced_issues


def test_closing_keywords_find_same_repository_issues() -> None:
    assert referenced_issues("Closes #3, fixes #4, RESOLVED #5") == {3, 4, 5}
    assert referenced_issues("Closes other/repo#6; mentions #7") == set()


def test_only_the_merged_prs_open_issues_are_closed() -> None:
    sha = "abc123"
    event = {
        "ref": "refs/heads/develop",
        "after": sha,
        "repository": {"full_name": "owner/repo"},
    }
    calls = []

    def api(method, path, payload=None):
        calls.append((method, path, payload))
        if path.endswith(f"/commits/{sha}/pulls"):
            return [
                {
                    "merged_at": "2026-12-19T08:00:00Z",
                    "base": {"ref": "develop"},
                    "merge_commit_sha": sha,
                    "body": "Closes #3 and fixes #4. Resolves #5.",
                },
                {
                    "merged_at": None,
                    "base": {"ref": "develop"},
                    "merge_commit_sha": "other",
                    "body": "Closes #9",
                },
            ]
        return {
            3: {"state": "open"},
            4: {"state": "closed"},
            5: {"state": "open", "pull_request": {}},
        }[int(path.rsplit("/", 1)[1])]

    assert process_push(event, api) == [3]
    assert ("PATCH", "/repos/owner/repo/issues/3", {"state": "closed"}) in calls
    assert all("/issues/9" not in path for _, path, _ in calls)


def test_other_branches_do_nothing() -> None:
    def api(*_args):
        raise AssertionError("API should not be called")

    assert process_push({"ref": "refs/heads/main"}, api) == []
