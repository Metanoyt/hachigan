# Profile lifecycle

This package executes Helm install, upgrade, and removal for versioned Hachigan profiles.

- Before upgrade/removal, verify the release identity and Hachigan ownership labels; never act on an unmanaged or mismatched release.
- Show reviewable diffs before upgrades and use rollback-on-failure behavior.
- Keep generated values temporary, avoid secret-bearing chart values, and clean up temporary files on success and error paths.
- Respect the profile's component selection and namespace. Preserve unrelated releases and nonempty/external namespaces.
- Cover Helm arguments, ownership checks, failures, and cleanup with fake-runner tests.
