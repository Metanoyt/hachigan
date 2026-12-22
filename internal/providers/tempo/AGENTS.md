# Tempo provider

This package searches traces using the shared service identity and returns bounded trace metadata.

- Keep searches scoped by service name/namespace and a bounded time range/result limit.
- Do not imply Hachigan instruments workloads; spans require an OTLP-producing application or explicit demo generator.
- Avoid logging span payloads or sensitive attributes. Test query encoding and partial/malformed responses.
