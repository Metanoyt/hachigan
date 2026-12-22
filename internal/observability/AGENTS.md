# Observability contracts

This package defines the shared provider interfaces and normalized metrics, log, trace, and mesh signal models.

- Keep provider-specific query and transport details out of these interfaces.
- Preserve the distinction between missing, unsupported, unavailable, and empty signals where the UI needs it.
- Bound signal counts and query windows at the contract boundary.
- Changes here affect multiple providers and UI flows; update package tests and all implementing adapters.
