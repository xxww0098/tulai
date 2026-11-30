# ADR-0004 · Frontend state ownership

Accepted in Wave 7, based on v0.1.45.

The Zustand store owns fetched snapshots and its subscription lifecycle. The workbench result grid owns its animation history. The test fixture resets both after a test. Putting the fixture dependency in the store produced five circular-import diagnostics from the production entry.

The production Vite build uses the bundler's resolved module graph to reject a static cycle involving application source. This covers aliases, re-exports and case-insensitive filesystems. A filename blacklist could only catch the original edge. Type-only imports disappear during compilation. Third-party-only cycles follow the bundler's normal logging policy.

`startTabRefreshes` maps a page to its eager snapshot reads. Direct callers request all page data. Topic-driven callers supply the invalidation matcher and reuse the same set of started reads if the shell changes page. A settings update can refresh both settings and accounts, whereas an accounts update on that page only refreshes accounts. Structured prompt parts follow the workbench response that requested them. Comparing a rule table, a configurable router and a private function favored the function because it uses the existing IPC readers and needs no registration lifecycle.
