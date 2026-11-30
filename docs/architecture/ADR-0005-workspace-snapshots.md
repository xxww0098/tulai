# ADR-0005 · Workspace snapshots

Accepted in Wave 7, based on v0.1.45.

A workspace is identified by provider and page. During startup of a run, its local queue is the authoritative snapshot until the engine reports the new run through a task or progress callback. The workbench view and the SQLite writer both call `workspaceQueue`. A page parked while another page runs retains its own records.

Previously the view checked `useRunView` while persistence only checked `running`. Both normal start and retry could write the preceding batch into the new session before the first callback. Keeping independent selectors would require synchronizing the same rule across UI and persistence. Comparing engine snapshots by pointer in every reader would also duplicate lifecycle knowledge.

SQLite owns snapshot assembly. Both public lookups select a header, its tasks and its sources in the same read-only transaction. The page lookup reports an empty result when the active row is missing. The ID lookup reports the existing missing-record error. Separate transactions for the child collections could mix records from concurrent writes. Keeping `*sql.Tx` on the private loaders makes the required consistency visible at their call sites.

After a restart, active or unrecognized stored statuses require individual review. Terminal records retain their account, outputs, error and timing. Completed fission similarity checks continue to use the existing quality-review action. The task domain classifies group retry eligibility once. The MyGo snapshot exposes that decision to both gallery buttons. The single action for unmatched wash results opens the saved directory.

An explicit retry normally starts a replacement batch. Fission and batches containing individual-review records retain the workspace queue. Rebuilt tasks carry their original index so the preparatory, live and final snapshots can update the same row even when prompts repeat or the scheduler splits a wash batch. The engine continues to assign dense indexes within the retry run. Both indexes are transient and the SQLite format stays the same.

A missing active row permits a new workspace. A SQLite read error leaves that provider/page unavailable for the process lifetime. The single session writer, page-specific settings, editor, imports and run start check the same slot. The interface identifies the affected page and the log keeps the SQLite diagnostic. After the database is repaired, reopening the app loads the original active session. Automatic reconciliation of a partially read session with a new draft would require an explicit product policy.

An interrupted row keeps its original stored status as evidence until the operator acts. Its workbench status is always individual review, including after another save and restart. This preserves the distinction from an already finished fission quality check even if an old error happens to contain its wording. Wash-source activity starts after the first durable write and uses only the inputs in the admitted batch.

The UI submits the action key supplied with a result tile or the group button. The actor recomputes it from the active workspace, session and relevant task contents before dispatching. A stale click cannot reinterpret a directory inspection as a new submission. Keys include a process-local run counter. A second click from an earlier run expires even when the new run ends with identical task contents. The original single and group IPC methods remain available to callers operating directly on the current workspace and share the same dispatcher.

The actor remembers timestamps from the last successful write or read of each provider/page. A failed write leaves that baseline intact. Rewash undo and run-preparation rollback retain their immutable timestamp snapshot. Removing a result preserves the timestamps of later records by their in-memory task index. An empty snapshot releases it. New snapshots use one-based ordinals. Existing rows with duplicate ordinals retain SQLite's stable row-ID order and original timestamps when next saved.
