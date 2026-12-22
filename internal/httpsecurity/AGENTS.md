# HTTP security helpers

This package contains shared endpoint validation and HTTP client safeguards for provider integrations.

- Reject malformed, credential-bearing, or unsupported URLs according to the documented endpoint policy.
- Authenticated remote endpoints require HTTPS; loopback exceptions must remain explicit.
- Do not follow redirects to unexpected origins or forward credentials across redirects.
- Keep validation centralized and add regression tests for malformed inputs, redirects, and credential leakage boundaries.
