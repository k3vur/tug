# Docker TUI -- Development Plan

## Process (every round)

1. **Implementation agents** - build features (may be 1-2 agents with non-overlapping file scopes)
2. **Git commit** - commit each logical change separately
3. **QC agent** - review code quality (correctness, edge cases, error handling, robustness), add tests for critical paths, flag and fix any code quality issues found
4. **Architect agent** - review code for clean architecture (separation of concerns, module boundaries, no god functions, consistent patterns), refactor if needed, AND keep architecture docs aligned with code
5. **Best practices agent** - lint, doc comments, code hygiene check
6. **Git commit** - commit any fixes from review agents
7. Assess remaining gaps, update this plan, start next round

---

## Round 1 (DONE)

Agents: Implementation, Architect, QC, Best Practices (all 4 in parallel)

- [x] Full inspect view with secret redaction (Ctrl-s)
- [x] Log search (/ in log view, n/N navigation, highlighting)
- [x] NO_COLOR / TERM=dumb support
- [x] Small terminal handling (min 60x10)
- [x] DOCKER_HOST passed to exec subprocess
- [x] ARCHITECTURE.md rewritten to match reality
- [x] 70+ critical path tests
- [x] Best practices audit (clean)
- [x] All quality gates passing

## Round 2 (IN PROGRESS)

Implementation agents:
- [ ] Command mode (`:`) with `:q`, `:filter`, `:sort`, `:all` + tab completion
- [ ] Timestamp toggle in logs (`t`)
- [ ] Shell not available error dialog
- [ ] Permission denied specific screen
- [ ] Filter result count in filter bar

After implementation:
- [ ] QC agent: test new features
- [ ] Architect agent: update docs
- [ ] Best practices agent: review

## Round 3 (PLANNED - if needed)

Remaining low-priority items to assess after round 2:
- Mouse click on footer action labels (UX Spec 4.2)
- Config file support (UX Spec 10) - skip unless specifically requested
- Any gaps found by review agents in round 2

---

## UX Spec Gap Tracker

| UX Spec Section | Feature | Status |
|-----------------|---------|--------|
| 2.2 | Columns & responsive layout | DONE |
| 2.3 | Sorting (1-6 keys, ^/v indicators) | DONE |
| 2.4 | Fuzzy filtering (/, Enter, Esc) | DONE |
| 3 | Layout (header, footer, colors) | DONE |
| 4.1 | Vim + arrow navigation | DONE |
| 4.2 | Mouse support (click rows, scroll) | PARTIAL - no footer click |
| 5.1 | All action keybindings | DONE |
| 5.2 | Confirmation dialogs (stop/delete) | DONE |
| 5.3 | Command mode (`:`) | Round 2 |
| 6.1 | Log viewer (follow, wrap, search) | DONE |
| 6.1 | Log timestamps toggle (`t`) | Round 2 |
| 6.2 | Shell session (handoff, detection) | DONE |
| 6.3 | Inspect view (structured, secrets) | DONE |
| 6.4 | Help overlay | DONE |
| 7 | Data refresh (2s list, 3s stats) | DONE |
| 8.1 | Docker daemon error + auto-retry | DONE |
| 8.2 | Shell not available dialog | Round 2 |
| 8.3 | Container disappears notification | DONE |
| 8.4 | Permission denied screen | Round 2 |
| 8.5 | No containers message | DONE |
| 8.6 | Filter result count (large lists) | Round 2 |
| 9 | Transient notifications | DONE |
| 10 | YAML config file | SKIP (zero-config works) |
| 11 | Accessibility (NO_COLOR) | DONE |
