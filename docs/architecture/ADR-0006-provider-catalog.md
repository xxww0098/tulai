# ADR-0006 · Provider catalog and fresh settings

Accepted in Wave 7.

The Go provider registry owns identity, ordering, names, quota tracking and per-provider daily limits. The scheduler owns its fallback daily limit and concurrency bounds. A deterministic fixture projects these values into TypeScript at build time. Regenerate it with `go generate ./cmd/tulai`. The regular Go suite compares the committed fixture with a fresh projection and checks the settings and browser service responses for a fresh store.

React owns marks and explanatory copy. Its presentation map must cover every generated provider ID at compile time. Browser, settings and workbench fallbacks read the same catalog before IPC is available and when a provider is missing from a snapshot. An explicit saved setting always takes precedence. For example, Doubao starts with a dynamic limit of zero. An unknown provider with no saved setting uses the general daily limit.

Keeping two handwritten catalogs previously allowed quota flags and daily limits to diverge while a regular expression checked only names and IDs. Loading the catalog through IPC would add startup ordering to preview and offline tests. A checked-in projection permits synchronous first render and keeps the Go registry usable without a new runtime dependency.
