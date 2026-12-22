# TUI state

This folder contains state and navigation types shared by the Bubble Tea model.

- Keep state independent from raw Kubernetes and provider API types.
- Model loading, success, empty, and failure states explicitly.
- Avoid side effects in state types; commands/effects belong in the parent TUI model.
