# Stackkeeper

A single-user Docker Compose updater for a Linux Docker host. Go serves the embedded UI. The browser needs no CDN or frontend build tools.

## Setup

Docker socket access gives effective root access to the host. Trust everyone who can edit stack files and build contexts. Keep the service on localhost, a private LAN or VPN, or behind a restricted HTTPS reverse proxy. Never expose it directly to the internet. HTTP carries credentials and session cookies in clear text.

1. Install Docker Engine with Compose v2 and Buildx. Put each project directly under an existing directory, for example `/srv/stacks/photos/compose.yml`. Use a unique Compose project name per stack.
2. In this directory run the following commands. The interactive hash generator comes from Debian's `apache2-utils` package.

```sh
cp .env.example .env
chmod 600 .env
htpasswd -nBC 12 operator
```

3. Edit `.env`. Set `STACKS_DIR`, `AUTH_USER` and the single-quoted bcrypt hash without the username prefix. Use a password of at most 72 bytes. If embedding a hash directly in Compose YAML, double every dollar sign, as in `AUTH_PASSWORD_HASH: "$$2y$$12$$..."`. Prefer the single-quoted value in `.env` with ordinary dollar signs.
4. Run `docker compose up -d --build` and open [localhost:8080](http://127.0.0.1:8080). The example publishes only on the host loopback interface. For a remote machine, use `ssh -N -L 8080:127.0.0.1:8080 user@host`. For HTTPS set `SESSION_SECURE=true`, preserve the original Host including port, disable response buffering and allow long streaming requests. Keep the internal listening port and Compose port mapping in sync.

The first build needs registry and Go module access. Image pulls require access to their registries. Sessions expire after 24 hours or on restart. The plaintext password fallback logs a warning. A missing user or password stops startup.

## Stacks

Discovery checks one directory level, preferring `compose.yml`, `compose.yaml`, `docker-compose.yml`, then `docker-compose.yaml`. Symlinked directories and files are rejected. Keep the same absolute stack path inside and outside the updater. Compose reads project files, build contexts and local environment files there. Other absolute bind sources need only exist on the host.

Stackkeeper reads the Compose project label from its own container. Set `SELF_STACK_NAME` to the actual updater project if inspection is unavailable. The application refuses to start without an identity. Use the same project names for manual and web operations. Projects started with a custom CLI project name should declare that name in their Compose configuration.

**Update** pulls non-buildable images and runs `up -d` on success. **Rebuild** adds `--build`. This can start stopped services. **Update all** works sequentially, skips Stackkeeper and continues after errors. Only one update or cleanup can run at once. Live logs include CLI exit codes and a final summary. Closing the tab leaves the operation running. Refresh to check status. The default timeout is 15 minutes per command.

### Creating a stack

Select **New stack** and enter a unique lowercase project name, the contents of `compose.yml` and optionally `.env`. Each file can be up to 1 MiB. Use the same name for any top-level `name` or `COMPOSE_PROJECT_NAME`. Use HTTPS or an SSH tunnel for secrets. Only paste trusted Compose configurations. A stack can control the host.

**Create only** saves a validated configuration. **Create and start** also runs `docker compose up -d` and streams its output. Files are created with mode 0600 under a new directory with mode 0700, owned by the owner of the stack root. Existing directories and detected project names are rejected. Validation failures discard the new files. If startup fails, fix the saved files and retry. The editor only edits the YAML. Change existing environment files on the host.

### Filters and editing

Search filters the current list as you type. It matches part of a stack directory, Compose project or container name regardless of case. Container name, State and Health must match the same container. Matching cards show the entire stack. Reset filters to enable Update all. Exited includes stopped containers. Dead is a separate Docker state.

### Removing and restoring stacks

Select **Remove**, check the directory and project, and enter the current Stackkeeper password. Use HTTPS or an SSH tunnel to protect the password. Stackkeeper runs `docker compose down` without volume deletion. Containers and their writable layers are removed. Docker volumes are retained, though anonymous volumes may need to be reattached manually.

After a successful shutdown the entire directory is moved to `STACKS_DIR/.stackkeeper-archive/<timestamp>-<suffix>/<original-name>`. The output shows the archive path. The archive is excluded from discovery. Archived files still take up disk space and may contain secrets. A failed shutdown leaves the directory in place.

To restore a stack, make sure its original name and path are unused, move the archived directory back to its original location, refresh the list and choose **Start**.

Edit Compose opens the selected UTF-8 Compose file (up to 1 MiB). Validate & save runs Compose configuration validation and replaces the file atomically. Reopen after a conflict. Use Update to deploy the saved changes. The updater project is protected. The editor requires a writable stack mount. Existing installations must change the stack mount from read-only to read-write and recreate Stackkeeper.

Anyone with editor access can read secrets in YAML and deploy privileged containers. Use trusted configurations only. Keep backups outside the managed directory.

### Controls and live logs

Start runs `compose up -d --no-recreate`, creating missing containers and starting stopped ones. Stop keeps the containers. Restart restarts existing services without applying YAML edits. Use Update for configuration changes. Stackkeeper blocks lifecycle actions on itself.

Logs shows the last 200 lines for one container and follows new output with timestamps. The browser keeps a limited history. Close the dialog to disconnect. Reconnect after a stop, or refresh the stack list after a container is replaced. Log access requires a signed-in session and a container belonging to a discovered stack. Logs may contain secrets.

Switch between Russian (default) and English on the sign-in page or navigation bar. The browser remembers the choice. The interface follows the system light or dark preference. Container and action logs support ANSI colors and highlight common plain-text log levels. Docker output stays in its original language.

## Disk & cache

Review Docker usage and optional BuildKit details. Each cleanup requires confirmation and affects the entire Docker daemon. Removing stopped containers discards their writable layers. Unused image cleanup can remove images needed to restart stacks after their containers were removed. System cleanup also removes stopped containers. No cleanup targets volumes.

## Tests

Run `go test ./...` and `go vet ./...` on Linux with Go 1.25 or newer. The Dockerfile runs tests in its build stage. Tests substitute a local CLI stub for destructive commands.

## License

[MIT](LICENSE)
