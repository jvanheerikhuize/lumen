---
id: FCT-0014
title: The household server publishes Lumen under a path prefix behind a shared sign-in portal
status: active
evidence: "Household server reverse proxy configuration (2026-11-30): the root path now serves an application portal with per-member access grants, and Lumen moves from the root to the /lumen/ prefix, which the proxy strips before forwarding."
---

## Statement
Lumen is no longer guaranteed to own the root path of its origin. The household server mounts it under a path prefix (`/lumen/`) and strips that prefix before the request reaches Lumen, so the browser-visible address and the address Lumen receives differ by the prefix.
