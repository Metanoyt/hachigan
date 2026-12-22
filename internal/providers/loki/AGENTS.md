# Loki provider

This package owns Loki query construction and bounded log result parsing.

- Keep selectors scoped to the requested namespace and application identity; bound lookback and result count.
- Treat log bodies as sensitive payloads. Avoid copying them into errors, debug output, or fixtures unless essential.
- Explain that collection is controlled by Alloy enrollment and that query access does not prove collection completeness.
- Test LogQL escaping, selector fallbacks, response limits, and malformed responses.
