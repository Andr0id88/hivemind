#!/usr/bin/env python3
"""Read-only Git integration inventory. Failed reads remain explicit errors."""
import argparse
import json
import os
import pathlib
import subprocess


def git(repo, *args):
    env = dict(os.environ, GIT_OPTIONAL_LOCKS="0")
    result = subprocess.run(
        ["git", "-c", "core.fsmonitor=false", "-C", str(repo), *args],
        capture_output=True, text=True, env=env, timeout=60,
    )
    if result.returncode:
        raise RuntimeError(result.stderr.strip() or f"git {args[0]} exited {result.returncode}")
    return result.stdout


def status_entries(raw):
    fields = iter(raw.split("\0"))
    out = []
    for field in fields:
        if not field:
            continue
        item = {"status": field[:2], "path": field[3:]}
        if "R" in field[:2] or "C" in field[:2]:
            item["original_path"] = next(fields)
        out.append(item)
    return out


def inventory(repo, target):
    repo = pathlib.Path(repo).resolve()
    result = {"repository": str(repo), "target": target, "worktrees": [], "branches": [], "errors": []}
    result["common_directory"] = git(repo, "rev-parse", "--path-format=absolute", "--git-common-dir").strip()
    result["target_tip"] = git(repo, "rev-parse", "--verify", f"{target}^{{commit}}").strip()
    for record in git(repo, "worktree", "list", "--porcelain", "-z").split("\0\0"):
        info = {}
        for field in record.split("\0"):
            if field:
                key, _, value = field.partition(" ")
                info[key] = value or True
        if "worktree" not in info:
            continue
        try:
            common = git(info["worktree"], "rev-parse", "--path-format=absolute", "--git-common-dir").strip()
            if pathlib.Path(common).resolve() != pathlib.Path(result["common_directory"]).resolve():
                raise RuntimeError("directory resolves to a different repository")
            info["changes"] = status_entries(git(info["worktree"], "status", "--porcelain=v1", "-z", "--untracked-files=all"))
            info["ignored"] = [
                p for p in git(info["worktree"], "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z").split("\0") if p
            ]
        except (RuntimeError, OSError, subprocess.TimeoutExpired) as exc:
            info["read_error"] = str(exc)
            result["errors"].append({"worktree": info["worktree"], "error": str(exc)})
        result["worktrees"].append(info)
    for line in git(repo, "for-each-ref", "--format=%(refname:short)\t%(objectname)\t%(upstream:short)", "refs/heads").splitlines():
        name, tip, upstream = line.split("\t")
        branch = {"name": name, "tip": tip, "upstream": upstream}
        # Count unique commits rather than interpreting every nonzero exit as unmerged.
        branch["commits_not_in_target"] = int(git(repo, "rev-list", "--count", f"{target}..{tip}").strip())
        result["branches"].append(branch)
    result["remote_refs"] = git(repo, "for-each-ref", "--format=%(refname:short) %(objectname)", "refs/remotes").splitlines()
    result["stashes"] = git(repo, "stash", "list", "--format=%gd %H %s").splitlines()
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("repository")
    parser.add_argument("--target", required=True, help="Explicit integration target, e.g. main or origin/main")
    args = parser.parse_args()
    try:
        report = inventory(args.repository, args.target)
    except (RuntimeError, OSError, subprocess.TimeoutExpired) as exc:
        print(json.dumps({"error": str(exc)}, indent=2))
        raise SystemExit(1)
    print(json.dumps(report, indent=2))
    raise SystemExit(1 if report["errors"] else 0)
