# VM Credential Storage

On macOS, NeMoCUA stores VM credentials in the user's login Keychain. Each VM
has one generic-password item under this service:

```text
com.nvidia.NemoCUA.vm-credentials.v1
```

On Linux, NeMoCUA stores VM credentials in:

```text
~/.nemocua/credentials.json
```

The Keychain item or file contains the SSH password, VNC password, and
service-auth token for each VM. `~/.nemocua/vms.yaml` contains the corresponding
non-secret VM metadata.

## Local protection

On macOS, the login Keychain encrypts credentials at rest and controls access to
them. NeMoCUA sends credential data to `/usr/bin/security` through standard
input. It does not put credential data in process arguments.

On Linux, `credentials.json` remains plaintext for this release. The following
file-system controls apply:

- `~/.nemocua/` is restricted to mode `0700`.
- `credentials.json`, `vms.yaml`, their temporary files, and the VM registry lock file are restricted to mode `0600`.
- Existing files with broader permissions are tightened when the VM store reads or writes them.
- Credential and registry file paths must be regular files; symbolic links in place of either file are rejected.

These controls prevent other local user accounts from reading the Linux file.
They do not protect credentials from software running as the same user, an
administrator, or anyone with access to the user's backups.

The macOS Keychain does not protect credentials from software that the user or
the Keychain authorizes to read the NeMoCUA items. NeMoCUA also holds decrypted
credentials in process memory while it establishes a connection.

Do not add `~/.nemocua/` to source control, support bundles, or cloud-synchronized folders. Consider excluding it from backups unless the backup system provides access controls appropriate for secrets.

## Migration

Older releases stored VM credentials inside `~/.nemocua/vms.yaml` or
`~/.nemocua/credentials.json`.

On macOS, the first VM registry operation after upgrading:

1. Locks the VM registry.
2. Reads the legacy credentials and any existing Keychain items.
3. Writes the active credentials to the Keychain through standard input.
4. Reads each Keychain item back and verifies its value.
5. Atomically rewrites `vms.yaml` without credential fields.
6. Removes the plaintext `credentials.json` file.

The Keychain value is authoritative when the Keychain and plaintext file both
contain credentials for the same VM. If a Keychain write or verification fails,
the migration stops and preserves the plaintext source for a later retry.

On Linux, the first registry operation moves credentials from `vms.yaml` to a
mode-`0600` `credentials.json` file.

If an operation is interrupted, the next command retries the migration.

## Displaying and deleting credentials

Normal list, status, JSON, progress, and log output does not include the service-auth token. `nemocua vm credentials <name>` is an explicit secret-revealing command and prints the stored VM credentials by design.

Removing or destroying a registered VM removes its Keychain item on macOS or
its `credentials.json` entry on Linux. Plaintext file deletion reduces accidental
exposure but should not be treated as guaranteed secure erasure on SSDs,
copy-on-write filesystems, or backups.
