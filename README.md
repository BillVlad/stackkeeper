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
4. Run `docker compose up -d --build` for a local build or follow [Prebuilt image](#prebuilt-image) below. Open [localhost:8080](http://127.0.0.1:8080). The example publishes only on the host loopback interface. For a remote machine, use `ssh -N -L 8080:127.0.0.1:8080 user@host`. For HTTPS set `SESSION_SECURE=true`, preserve the original Host including port, disable response buffering and allow long streaming requests. Keep the internal listening port and Compose port mapping in sync.

The first build needs registry and Go module access. Image pulls require access to their registries. Sessions expire after 24 hours or on restart. The plaintext password fallback logs a warning. A missing user or password stops startup.

### Prebuilt image

GitHub Actions publishes Linux AMD64 and ARM64 images to GHCR on pushes to `master`. Use `latest` or pin a build with `sha-<full commit SHA>`. In `.env`, set `STACKKEEPER_IMAGE=ghcr.io/OWNER/stackkeeper:latest` with the lowercase repository owner. For a private package, [sign in to GHCR](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry#authenticating-to-the-container-registry) with package read access first.

Run this for installation and updates with Docker Compose v2 supporting [!reset](https://docs.docker.com/reference/compose-file/merge/#reset-value).

```sh
docker compose -f compose.yml -f compose.ghcr.yml up -d --pull always --no-build
```

If you use the optional host proxy helper, include `-f compose.proxy.yml` after the other files. Update Stackkeeper itself from the host, since its dashboard protects its own stack.

## Stacks

Discovery checks one directory level, preferring `compose.yml`, `compose.yaml`, `docker-compose.yml`, then `docker-compose.yaml`. Symlinked directories and files are rejected. Keep the same absolute stack path inside and outside the updater. Compose reads project files, build contexts and local environment files there. Other absolute bind sources need only exist on the host.

Stackkeeper reads the Compose project label from its own container. Set `SELF_STACK_NAME` to the actual updater project if inspection is unavailable. The application refuses to start without an identity. Use the same project names for manual and web operations. Projects started with a custom CLI project name should declare that name in their Compose configuration.

**Update** pulls non-buildable images and runs `up -d` on success. **Rebuild** adds `--build`. This can start stopped services. **Update all** works sequentially, skips Stackkeeper and continues after errors. Only one update or cleanup can run at once. Live logs include CLI exit codes and a final summary. Closing the tab leaves the operation running. Refresh to check status. The default timeout is 15 minutes per command.

### Checking and deploying

Check updates compares deployed image digests with raw registry manifests via Buildx. A matching index or child digest counts as current. Checks run on demand. Force refresh bypasses the 30-minute memory cache. Built, untagged and digest-pinned images are treated as local. Missing registry access or Buildx yields Unknown. Update outdated checks again using the cache and updates only stacks with a known mismatch. Set the service label `stackkeeper.skip=true` to exclude the entire project from both bulk actions. Manual actions remain available.

Compose loads the base file followed by the first existing `compose.override.yml` or `compose.override.yaml`. The .env tab starts masked. Reveal to edit. Preview rendered config uses saved files and can print secrets. Apply runs `up -d` without a separate pull. Update pulls first. Dry run simulates Apply. The toolbar flags control builds, orphan removal, forced recreation and waiting for readiness. Service rows offer restart, stop, pull and redeploy, and HTTP links to published TCP ports on the browser hostname.

External stacks lists unmanaged Compose projects without controls. In New stack, paste a trusted docker run command to draft YAML locally. Review port, volume, environment, name, restart, network and command mappings before saving. Shell expansion is unsupported.

### File permissions and socket proxy

Set `READ_ONLY=true` to block creation, edits, removal, archive changes and daemon proxy writes. You can also mount the stack directory read-only. Docker operations including deployment and cleanup remain enabled. This mode does not restrict Docker API privileges.

To use docker-socket-proxy, attach Stackkeeper and the proxy to a private Docker network, mount the socket only in the proxy, remove the socket mount from compose.yml and set `DOCKER_HOST=tcp://socket-proxy:2375` in .env. Use the actual proxy service name. Keep the port unpublished. Allow only the Docker API routes needed for enabled operations. Deployments require write access. Set SELF_STACK_NAME if inspection is blocked. This is separate from the optional daemon HTTP proxy helper.

### Creating a stack

Select **New stack** and enter a unique lowercase project name, the contents of `compose.yml` and optionally `.env`. Each file can be up to 1 MiB. Use the same name for any top-level `name` or `COMPOSE_PROJECT_NAME`. Use HTTPS or an SSH tunnel for secrets. Only paste trusted Compose configurations. A stack can control the host.

**Create only** saves a validated configuration. **Create and start** also runs `docker compose up -d` and streams its output. Files are created with mode 0600 under a new directory with mode 0700, owned by the owner of the stack root. Existing directories and detected project names are rejected. Validation failures discard the new files. If startup fails, fix the saved files and retry. The editor also creates or updates .env.

### Filters and editing

Search filters the current list as you type. It matches part of a stack directory, Compose project or container name regardless of case. Container name, State and Health must match the same container. Matching cards show the entire stack. Reset filters to enable Update all. Exited includes stopped containers. Dead is a separate Docker state.

### Removing and restoring stacks

Select **Remove**, check the directory and project, and enter the current Stackkeeper password. Use HTTPS or an SSH tunnel to protect the password. Stackkeeper runs `docker compose down` without volume deletion. Containers and their writable layers are removed. Docker volumes are retained, though anonymous volumes may need to be reattached manually.

After a successful shutdown the entire directory is moved to `STACKS_DIR/.stackkeeper-archive/<timestamp>-<suffix>/<original-name>`. The output shows the archive path. The archive is excluded from discovery. Archived files still take up disk space and may contain secrets. A failed shutdown leaves the directory in place.

Open **Archive** to see saved copies. **Restore** moves the directory back without starting any containers. Choose **Start** in Stacks when ready. An occupied original path blocks restoration. **Delete permanently** recursively deletes only the selected archived directory, including its local data and secrets. Docker volumes are left alone. Both actions require your Stackkeeper password. The archive is on the same host and does not replace a backup.

Edit Compose opens the selected UTF-8 Compose file (up to 1 MiB). Validate & save runs Compose configuration validation and replaces the file atomically. Reopen after a conflict. Use Apply or Update to deploy the saved changes. The updater project is protected. The editor requires a writable stack mount. Existing installations must change the stack mount from read-only to read-write and recreate Stackkeeper.

Anyone with editor access can read secrets in YAML and deploy privileged containers. Use trusted configurations only. Keep backups outside the managed directory.

### Controls and live logs

Start runs `compose up -d --no-recreate`, creating missing containers and starting stopped ones. Stop keeps the containers. Restart restarts existing services without applying YAML edits. Use Update for configuration changes. Stackkeeper blocks lifecycle actions on itself.

Select Logs for a container or Stack logs for the full project. Choose 200, 1000 or all lines, filter by text or regex, pause auto-scroll and download the buffered history as a .log file. The browser keeps a limited history. Close the dialog to disconnect. Reconnect after a stop, or refresh the stack list after a container is replaced. Log access requires a signed-in session and a discovered stack. Logs may contain secrets.

**Stop operation** cancels the active Docker CLI process group and skips later commands in the queue. Closing the page alone does not stop work. Reload the page to regain the stop button. Docker may finish requests it has already received. Inspect the resulting state before retrying. Completed changes cannot be undone by cancellation.

Switch between Russian (default) and English on the sign-in page or navigation bar. The browser remembers the choice. The interface follows the system light or dark preference. Container and action logs support ANSI colors and highlight common plain-text log levels. Docker output stays in its original language.

## Disk & cache

Review Docker usage and optional BuildKit details. Each cleanup requires confirmation and affects the entire Docker daemon. Removing stopped containers discards their writable layers. Unused image cleanup can remove images needed to restart stacks after their containers were removed. System cleanup also removes stopped containers. No cleanup targets volumes.

## Optional Docker Engine proxy

For a rootful Linux Docker Engine using systemd, the standard `docker.service` and `/etc/docker/daemon.json`. Check [Docker's daemon proxy guide](https://docs.docker.com/engine/daemon/proxy/) first. Docker Desktop, rootless engines, custom config paths and conflicting daemon flags are outside this helper's scope.

Run the following from the checked-out project on the Docker host. Review the installer before running it as root. The helper is optional. The ordinary Compose file works without it.

```sh
doas bash install-proxy.sh
docker compose -f compose.yml -f compose.proxy.yml up -d --build
```

Keep both `-f` arguments for future deployments. The host helper listens on a root-only Unix socket under `/run/stackkeeper-proxy`. The override mounts that directory read-only into Stackkeeper. No TCP listener or host configuration directory is exposed. To uninstall, redeploy with just `compose.yml` and disable the service with `doas systemctl disable --now stackkeeper-proxy`. This leaves the current daemon configuration in place.

The host helper is installed separately. Updating the dashboard image does not update the helper. A missing, empty or whitespace-only `daemon.json` is treated as an empty object without writing anything on read. Older helpers require `{}` in an existing empty file. A non-empty file must contain a valid JSON object. Preserve existing settings when correcting it.

In **Docker proxy**, enter the full replacement HTTP and HTTPS proxy URLs and optional comma-separated NO_PROXY entries. A typical HTTPS proxy URL is `http://proxy.example:3128`. Use HTTPS or an SSH tunnel to reach Stackkeeper. Enter the Stackkeeper password and confirm. Existing URLs are never returned to the browser. **Remove proxy** clears the daemon's JSON proxy section. Environment variables set elsewhere may still take effect.

**Applying changes restarts Docker on the entire host.** This can stop containers and disconnect Stackkeeper. Have SSH access ready. The helper preserves other daemon options, backs up an existing file to `/etc/docker/daemon.json.stackkeeper.bak`, validates the replacement with `dockerd --validate` and schedules a restart. If restart fails it attempts to restore the previous file and restart again. This cannot detect an unreachable proxy. Sign back in to check the status. For recovery inspect `sudo journalctl -u docker -u stackkeeper-proxy`. The configuration and backup may hold plaintext credentials.

## Tests

Run `go test ./...` and `go vet ./...` on Linux with Go 1.25 or newer. The Dockerfile runs tests in its build stage. Tests substitute a local CLI stub for destructive commands.

## License

[MIT](LICENSE)
