# ADR-0005 · Workspace snapshots

Accepted in Wave 7, based on v0.1.45.

A workspace is identified by provider and page. During startup of a run, its local queue is the authoritative snapshot until the engine reports the new run through a task or progress callback. The workbench view and the SQLite writer both call `workspaceQueue`. A page parked while another page runs retains its own records.

Previously the view checked `useRunView` while persistence only checked `running`. Both normal start and retry could write the preceding batch into the new session before the first callback. Keeping independent selectors would require synchronizing the same rule across UI and persistence. Comparing engine snapshots by pointer in every reader would also duplicate lifecycle knowledge.
