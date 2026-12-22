# Application integration

This package connects the orchestrator, state, and TUI at the application level.

- Keep startup wiring and screen lifecycle here; domain rules belong in their owning internal packages.
- Maintain responsive navigation and avoid blocking the UI on optional telemetry during initial inventory.
- Ensure confirmation and cancellation flow remains explicit for mutations.
- Test application-level state transitions using stubs rather than live providers.
