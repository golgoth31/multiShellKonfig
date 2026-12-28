# Security invariants

- `securefs` functions take a trusted base directory (symlinks to it are followed) and an untrusted name below it. Do not pass a user-controlled path as the base.
- Reads follow symlinks that stay inside the base. Writes reject every symlink below the base.
- Only `securefs.EnsureDir` may chmod an existing directory, and only for directories owned by msk. `msk ns` writes next to the user's kubeconfig, whose directory mode must not change.
- `konfig.CredentialPolicy` is the single credential policy; its zero value refuses exec plugins and credential files outside the kubeconfig directory. New credential sources must go through it.
- Only the current context's cluster and user are checked and inlined; unrelated entries must not block a command.
- Credential files are inlined before client-go sees the config, so it never opens an unchecked path.
- Namespace completion stays offline and never runs an exec plugin.
- Validate namespaces and file IDs before building a path from them.

Design doc (French): `docs/superpowers/specs/2026-12-28-cli-security-hardening-design.md`.
