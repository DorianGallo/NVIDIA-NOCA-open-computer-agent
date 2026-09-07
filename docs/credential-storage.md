# VM Credential Storage

NeMoCUA stores VM credentials in:

```text
~/.nemocua/credentials.json
```

The file contains the SSH password, VNC password, and service-auth token for each VM, keyed by the stable VM ID. `~/.nemocua/vms.yaml` contains the corresponding non-secret VM metadata.

## Local protection

Credentials are stored as plaintext JSON. NeMoCUA does not encrypt this file at rest or place it in an operating-system keychain.

- `~/.nemocua/` is restricted to mode `0700`.
- `credentials.json`, `vms.yaml`, their temporary files, and the VM registry lock file are restricted to mode `0600`.
- Existing files with broader permissions are tightened when the VM store reads or writes them.
- Credential and registry file paths must be regular files; symbolic links in place of either file are rejected.

These controls prevent other local user accounts from reading the file. They do not protect credentials from software running as the same user, an administrator, or anyone with access to the user's backups.

Do not add `~/.nemocua/` to source control, support bundles, or cloud-synchronized folders. Consider excluding it from backups unless the backup system provides access controls appropriate for secrets.

## Migration

Older releases stored VM credentials inside `~/.nemocua/vms.yaml`. On the first VM registry operation after upgrading, the CLI:

1. Locks the VM registry.
2. Reads the legacy credentials.
3. Writes and syncs `credentials.json` with mode `0600`.
4. Atomically rewrites `vms.yaml` without credential fields.

If the operation is interrupted before the metadata rewrite, the next command retries the migration. When both files contain credentials for the same VM, `credentials.json` is authoritative.

## Displaying and deleting credentials

Normal list, status, JSON, progress, and log output does not include the service-auth token. `nemocua vm credentials <name>` is an explicit secret-revealing command and prints the stored VM credentials by design.

Removing or destroying a registered VM removes its entry from `credentials.json` while preserving credentials for other VMs. File deletion reduces accidental exposure but should not be treated as guaranteed secure erasure on SSDs, copy-on-write filesystems, or backups.
