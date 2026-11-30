# Archive retained local tasks

GitHub issue state and local task state are independent. Closing an issue does not
prove that an old local worktree was merged, nor does it remove that task record.

In **Work → Tasks**, select a stopped task and choose **Archive task…**.
Review the confirmation before archiving. The task leaves normal work queues and
overlap warnings. Its files, branch, check results and history remain. Archiving
neither changes GitHub nor records a successful check, merge or publication.
Conflicted files and a paused Git merge are retained unchanged.

Use the **Archived** filter to find it again. **Restore to Work…** re-shows the
record without starting an agent or changing files. A session detected on an
archived worktree remains visible in ordinary work so it can be inspected and the
record restored. Restoring revalidates the linked board item without starting an
agent or review; archived work does not satisfy a dependency that requires a successful merge.
A later actual merge can satisfy that dependency.

Archiving requires a verified stopped worktree and no running task operation or
review. Failed session/review reads remain errors. If a saved review's runner
status is unknown or its runner record is missing, inspect the saved run in Tools
and resolve its runtime evidence before retrying. Viewing it alone does not clear
unknown status. The app does not infer that it finished. A cancellation request
also blocks until execution has recorded its end. Restore is metadata-only and
does not require a stopped session.
The guard serializes Hivemind launches and operations; it cannot stop an external
terminal from starting after the check. No files are removed in that case.

**Discard…** remains a separate destructive action with its existing loss review.
Archive is the safe way to put aside retained local work that you no longer want
in active queues.
