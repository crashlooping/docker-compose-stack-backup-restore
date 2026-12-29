# docker-compose-stack-backup-restore 🚀

Easily back up, encrypt, and restore your Docker Compose stacks—including all volumes and filesystems—with a single tool!

---

## 🔒 How encryption works

- If you set a `password` in your `config.yaml`, all backup files (`.tar.gz`, `.zip`, `.tar.zst`) are encrypted automatically after creation using AES-256-GCM authenticated encryption.
- Encrypted backups are saved with an additional `.enc` extension (e.g., `backup_stack_20250521_123456.tar.gz.enc`).
- The original, unencrypted backup file is deleted after encryption for safety.
- To restore or decrypt, the tool will use the password from your config, or prompt you to enter it if not set.
- Encryption and decryption are performed locally using Go's standard library—no external tools or services are required.
- Only someone with the correct password can decrypt and restore your backup files.
- For strong security, your password **must be at least 16 characters long**. Shorter passwords are not accepted by the tool.

---

## 📦 Usage

### 1️⃣ Create your `config.yaml`

Copy the provided example file and adjust it to your needs:

```cmd
copy config.example.yaml config.yaml
```

Edit `config.yaml` to specify:

- 📁 The backup formats you want (`tar.gz`, `zip`, `zst`, or multiple)
- 🗂️ One or more source folders to back up
- 🎯 The target folder where all backups will be stored
- 🔑 (Optional) A password for encryption (must be at least 16 characters)
- ♻️ (Optional) Maximum number of backups to retain (`max_backups`)
- **prefix**: Required. All backup files will be prefixed with this value (e.g., `dcsbr_backup_stackname_...`).

**Example `config.yaml`:**

```yaml
backup:
  formats: ["zst"]              # tar.gz, zip, zst, or multiple
  sources:
    - ~/docker/authentik
    - ~/docker/uptime-kuma
  # Optional: sources stopped & backed up FIRST, restarted LAST (after every
  # regular source). Ideal for monitoring tools (e.g. uptime-kuma) so they
  # don't report other stacks going down during the backup run. Do NOT list a
  # path in both `sources` and here.
  sources_first_last:
    - ~/docker/uptime-kuma
  target: ~/backup
  password: your-very-strong-password-here # optional, must be >16 chars
  max_backups: 10               # optional, default is 10
  prefix: dcsbr                 # required, prefix for all backup files
  sudo_required: false          # optional, default is false. Set to true if you need sudo to access the source directories
```

---

### 2️⃣ Run the tool

Build or run the tool from the project root:

```sh
# Build (Windows example)
go build -o dcsbr.exe ./cmd/dcsbr

# Or run directly
go run ./cmd/dcsbr
```

The tool will read your `config.yaml` and back up all specified stacks to the target folder in the selected formats. 🗃️

💡 **Tip:**  
You can adjust the config at any time to add/remove stacks, change backup formats, or set retention.

---

### 3️⃣ CLI Commands

- **Version:** Run `dcsbr.exe --version` or `dcsbr.exe version` without a configuration file.
  The command prints the Go module version or `dev` for an unversioned build.
  To specify a release version at build time:

  ```sh
  go build -ldflags "-X main.version=v1.2.3" -o dcsbr.exe ./cmd/dcsbr
  ```

- **Backup:**

  ```sh
  dcsbr.exe backup
  ```

  All backup files will be prefixed with the configured value (e.g., `dcsbr_backup_...`).

  Before starting, the tool prints the planned backup order and asks for confirmation. Use `--yes` (or `-y`) to skip the prompt — useful for cron/automated backups:

  ```sh
  dcsbr.exe backup --yes
  ```

- **Backup a single source:**

  ```sh
  dcsbr.exe backup .develop/authentik
  ```

  Only the specified source from the `sources` list in your config.yaml will be backed up. If the source is not found, an error will be printed. If no source is specified, all sources will be backed up.

  > **Ordering:** When backing up all sources, any path in `sources_first_last` is stopped and backed up **first**, then every regular source is backed up (restarting each as usual), and finally the `sources_first_last` stacks are restarted **last**. This keeps monitoring tools from alerting on the other stacks going down during the run.

- **Restore:**

  ```sh
  dcsbr.exe restore --target <restore-folder> <backup-archive>
  ```

  - `<backup-archive>` must start with the configured prefix (e.g., `dcsbr_backup_...`).
  - The tool auto-detects the stack name from the archive and restores to `<restore-folder>/<stack-name>`.
  - Fails if the target folder already exists.
  - Prompts for confirmation before restoring.
  - Supported formats: `.tar.gz`, `.zip`, `.tar.zst`, `.enc` (encrypted).

- **Decrypt:**

  ```sh
  dcsbr.exe decrypt --target <target-folder> <backup-archive>
  ```

  - `<backup-archive>` must start with the configured prefix (e.g., `dcsbr_backup_...`).
  - The decrypted file will be written to `<target-folder>` with the `.enc` extension removed.
  - If you have a password in your config, it will be used automatically. Otherwise, you will be prompted for the password.

- **Verify config:**

  ```sh
  dcsbr.exe verify
  ```

  Prints and verifies the config.yaml file, masking the password field.

- **Help:**

  ```sh
  dcsbr.exe --help
  ```

  Shows all available commands and options.

---

### 4️⃣ Backup retention

- The tool supports automatic backup retention via the `max_backups` config option (default: 10).
- After each backup, the tool counts **all** backup files for a stack (across all formats — `tar.gz`, `zip`, `zst`, encrypted or not) and prunes the oldest ones, keeping only the most recent `max_backups`.
- This means switching formats is safe: old-format backups will naturally cycle out as new backups are created.
- Set `max_backups` to `0` for unlimited retention.

---

### 5️⃣ Permissions & Docker notes

- The tool checks for unreadable files before stopping the stack and will warn you about permission errors.
- If you see permission errors, try running the tool with elevated privileges (e.g., `sudo` on Linux/Mac).
- All Docker operations use the `alpine:3` image for volume export/import.
- Empty folders are included in backups.
- In CI, Docker-dependent tests are skipped if Docker is not available.
- Config validation verifies that all source paths exist and the target directory is writable before any backup starts.

---

### 6️⃣ Supported formats

| Format | Extension | Compression | Speed | Notes |
|---|---|---|---|---|
| **tar.gz** | `.tar.gz` | Gzip (single-thread) | Medium | Good default, stdlib only |
| **zip** | `.zip` | Deflate | Medium | Universal compatibility |
| **zst** | `.tar.zst` | Zstandard (multithreaded) | Fastest | ~3-5× faster than gzip, better ratio |

### 7️⃣ Limitations & known issues

- Only supports Docker Compose stacks (not Swarm or Kubernetes).
- Requires Docker to be installed and accessible in your PATH.
- Password-based encryption uses AES-256-GCM; do not lose your password—backups cannot be decrypted without it.
- Retention is applied per stack (all formats combined), not per format.

---

## 🛠️ Features

- Multi-format backup: `tar.gz`, `zip`, and/or `zst` (Zstandard multithreaded)
- Backs up both stack folders and all Docker volumes
- Supports multiple source stacks
- Cross-platform (Windows, Linux, macOS)
- Simple YAML configuration
- Password-based AES-256-GCM authenticated encryption
- Backup retention with automatic pruning across all formats
- Config validation at startup (source paths, target writability)
- Path traversal protection on extraction
- Runtime timing output for backup and restore
- Includes empty folders and checks for permission errors
- Concurrent archive creation for multiple formats

---

## 🤝 Contributing

Pull requests and issues are welcome! See the code, suggest improvements, or open an issue if you find a bug.

---

## 📄 License

MIT

---

## ℹ️ AI Assistance

This project was developed with the assistance and guidance of GitHub Copilot.

---
