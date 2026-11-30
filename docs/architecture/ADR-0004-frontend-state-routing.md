# ADR-0004 · Frontend state ownership

Accepted in Wave 7, based on v0.1.45.

The Zustand store owns fetched snapshots and its subscription lifecycle. The workbench result grid owns its animation history. The test fixture resets both after a test. Putting the fixture dependency in the store produced five circular-import diagnostics from the production entry.

The production Vite build uses the bundler's resolved module graph to reject a static cycle involving application source. This covers aliases, re-exports and case-insensitive filesystems. A filename blacklist could only catch the original edge. Type-only imports disappear during compilation. Third-party-only cycles follow the bundler's normal logging policy.
