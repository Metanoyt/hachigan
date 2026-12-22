# Terminal UI

This package owns Bubble Tea navigation, state transitions, interaction, and display of orchestrated views.

- Keep API and query logic out of the TUI; request normalized views/actions from internal services.
- Distinguish unknown/unavailable signals from unhealthy infrastructure and show useful next steps for missing telemetry.
- Make mutation target and effect visible before confirmation; cancellation must not mutate.
- Keep rendering helpers deterministic and test important user-visible output.
