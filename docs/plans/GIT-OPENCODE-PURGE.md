# OpenCode artifact history purge — 19 November 2026

Scope: remove the complete `.opencode/` path from local and GitHub Git history,
add `.opencode/` to `.gitignore`, and preserve unrelated files and uncommitted
work. The user explicitly authorized both local rewriting and GitHub publication.
No database migration, application change or service restart is commissioned.

The tracked screenshot is217094 bytes, blob
`a298776bd76fff4fed3fc61979bd151895612ad2`. Its original SHA256 is
`9bf645689b87911d1c637e2bba3cec8758cd23d4df842bb35154ad4c4e0d54ae`.

Private, ignored preparation and recovery directory:
`.local/git-opencode-purge-20261119-pc9pds7l/`. It retains the verified original
Git metadata, screenshot, local changes, complete original GitHub mirror,
rewrite commit map, cleaned mirror and verification. These deliberately retain
original history for recovery; they are excluded from publication.

Preparation uses pinned git-filter-repo v2.47.0, downloaded as a standalone
development tool. It removes `.opencode/`, keeps empty and degenerate commits,
and creates no replacement references that could retain the original history.
All84 original commits were checked: every non-artifact file entry and blob,
parent mapping, author and committer agree; the artifact path and blob are
absent from the cleaned history/object database, and `git fsck --full` passes.
A separate prevention commit changes only `.gitignore` on `master`.

Publication uses an explicit list of nine writable branch references, an exact
old-object-ID lease for each, and `git push --atomic`. Never use an unrestricted
mirror push: the original mirror also contains GitHub-owned pull-request refs.
Reject changes to any expected branch or the branch set before publication.
The prepared checkout preserves the local recovery record exactly and retains
the screenshot as an ignored local file. Snapshot all tracked working files,
recheck the current metadata/files, then install the prepared Git directory and
working files only after successful publication. Keep the retired Git directory
private instead of deleting it. Verify all local/remote writable refs, history,
object absence, ignore behavior, worktree changes and Git integrity afterward.

Failure/recovery: stop on changed inputs, a failed lease, branch protection or
atomic-push failure; keep the existing checkout and all backup artifacts. If local
installation is interrupted after publication, finish from the prepared checkout
and retained working-file snapshot. Restoring the retired Git directory and
working snapshots reverses the local installation; reverting the shared rewrite
requires a separately approved, guarded remote restoration. Do not discard user
changes or force over intervening remote work.

Limits: rewritten commit IDs invalidate old revision links and signatures;
retain the commit map rather than changing historical evidence claims. Existing
clones must resynchronize to the rewritten branches before pushing. GitHub-owned
pull-request refs and cached views cannot be rewritten through Git; repository
owner/GitHub Support follow-up is needed if removal from those retained views is
required. Application suites do not verify a Git history purge and are not part
of this maintenance task. Actual publication/install results belong in DEV-GIT-002
in the existing task registry and the private verification report.
