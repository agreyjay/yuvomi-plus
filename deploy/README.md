# Install on Unraid

Use a test household first. The Unraid template works with an independent Nginx Proxy Manager (NPM) host. Keep the existing Yuvomi proxy host and add one custom location for Plus. No additional hostname or public DNS entry is needed.

These examples use `192.0.2.10` for Unraid and `yuvomi.example.test` for the private HTTPS site. Substitute your own addresses. Choose **one** deployment method.

| Method | NPM forwards the Plus path to | Network requirement |
| --- | --- | --- |
| Unraid Docker tab (default) | `192.0.2.10:3334` | NPM can reach the Unraid private address |
| Docker Compose (alternative) | `yuvomi-plus:8080` | NPM and Plus share a user-defined Docker network |

## Switching from the Zone Cleaning module

Yuvomi treats `yuvomi-plus` as a new module. If you installed `zone-cleaning`, use these steps once. Fresh installations can skip this section.

1. Record existing role and widget permissions. Stop the companion and back up its data directory as described under [recovery](#backup-upgrade-and-recovery). Keep the old module files and image for rollback.
2. Disable the old Zone Cleaning entry in Yuvomi. Build and start the matching Plus service with the **same data mount and database file**. The schema and stored plan, assignments and history are unchanged. No JSON import is needed.
3. Change the existing proxy location from `/api/extensions/zone-cleaning/` to `/api/extensions/yuvomi-plus/`. Keep the same proxy target.
4. Install and enable Yuvomi Plus as a new module. Review access for every role under `ext:yuvomi-plus` before resuming use. Reapply widget permissions and replace any old Cleaning today dashboard tile. Update bookmarks to `/m/yuvomi-plus`.
5. Verify your existing plan and history. Leave the old module disabled. To roll back, disable Yuvomi Plus and switch the service, proxy location and module back together.

## 1. Build the local image

From the Unraid terminal, use a temporary checkout for the build. If you already built the same application revision, skip the build. Keep the source directory separate from the persistent SQLite data.

```sh
git clone --branch main --single-branch https://github.com/agreyjay/yuvomi-plus.git /tmp/yuvomi-plus
cd /tmp/yuvomi-plus
docker build -t yuvomi-plus:local .
```

For a new installation, create a dedicated appdata directory. If it already exists, verify ownership and preserve its contents. The image runs as UID 1000. Use local storage with SQLite locking support, preferably a dedicated pool path. Keep this directory separate from Yuvomi's database and module files.

```sh
mkdir -m 700 /mnt/user/appdata/yuvomi-plus && chown 1000:1000 /mnt/user/appdata/yuvomi-plus
```

## 2. Start the companion

| Setting | Example | Purpose |
| --- | --- | --- |
| `PUBLIC_ORIGIN` | `https://yuvomi.example.test` | Exact HTTPS origin used in the browser |
| `YUVOMI_URL` | `http://192.0.2.10:3333` | Existing Yuvomi server reachable from Plus |
| `TZ` | `America/New_York` | Household IANA time zone |
| Plus data | `/mnt/user/appdata/yuvomi-plus` | Host directory mounted read/write at `/data` |

Omit trailing slashes on both origins. Use the address and port of **Yuvomi** for `YUVOMI_URL`. In this example, Yuvomi listens on host port `3333` and Plus uses `3334`. Keep the internal connection trusted because Plus forwards the Yuvomi session cookie.

### Unraid Docker tab

1. Check that host port `3334` is available. Bridge publishing can expose a port on all host interfaces. Restrict the chosen TCP port to the proxy host using appropriate network or Docker-aware firewall rules. Keep it off the public internet.
2. From the checkout root, copy the [template](yuvomi-plus.xml) into Unraid's user templates.

   ```sh
   cp -i deploy/yuvomi-plus.xml /boot/config/plugins/dockerMan/templates-user/my-yuvomi-plus.xml
   ```

3. Under **Docker → Add Container**, select the user template **yuvomi-plus**. Use repository `yuvomi-plus:local` and network type **Bridge**.
4. Set **Plus API port** to `3334` or another available host port. Leave the container target at `8080/tcp`. Enter the settings above and apply.
5. Verify the published mapping with `docker port yuvomi-plus 8080/tcp`. From the proxy host, run `curl -fsS http://192.0.2.10:3334/health`. Expect `{"ok":true}`. This checks connectivity only.

**Updating an existing container** — Copying the XML does not change a running container. Save your current settings first. In **Docker → yuvomi-plus → Edit**, select **Bridge** and add a TCP port mapping from host `3334` to container `8080` if missing. Preserve the data mount and environment values, updating `YUVOMI_URL` if it used a Docker-only hostname. Apply and update NPM to match. A template-only change requires no image rebuild.

### Docker Compose alternative

The supplied Compose file keeps the shared network arrangement and publishes no host port. Use it when NPM can resolve `yuvomi-plus` on the same Docker network. Copy `.env.example` to `.env`, set `PROXY_NETWORK` to that network and `PLUS_DATA` to the host data directory. Set the other variables from the table. A Docker name in `YUVOMI_URL` works only when Plus can resolve and reach that name.

```sh
docker compose config --quiet
docker compose up -d --no-build --pull never
docker compose ps
```

## 3. Route the API in Nginx Proxy Manager

Edit the existing private HTTPS proxy host for Yuvomi. Keep its main destination unchanged. Under **Custom Locations**, add one entry using the column for your deployment.

| Field | Unraid Bridge | Shared network Compose |
| --- | --- | --- |
| Location | `/api/extensions/yuvomi-plus/` | `/api/extensions/yuvomi-plus/` |
| Scheme | `http` | `http` |
| Forward Hostname / IP | `192.0.2.10` | `yuvomi-plus` |
| Forward Port | `3334` or your chosen host port | `8080` |

Preserve the entire request path, Origin, cookies, Set-Cookie and both X-Plus-CSRF and X-Plus-Version headers. Allow HEAD for backup metadata and POST uploads up to 8 MiB for restore. Use no rewrite or cache. Retain the same private access restrictions on the custom location. If NPM uses an access list, verify it actually applies to this location. Keep all other requests, including module assets and login, routed to Yuvomi.

Direct IP access to the Yuvomi port bypasses this location. Use the HTTPS hostname for Plus. No offline fallback or prototype data import is provided.

## 4. Install the interface

- **GitHub install** — With web installation enabled, use Add custom module and paste the GitHub URL of the matching branch or tag. For a build from main use `https://github.com/agreyjay/yuvomi-plus/tree/main/modules/yuvomi-plus`. The module installer copies only the interface. Build the server from the same revision.
- **Folder install** — Copy `modules/yuvomi-plus` into Yuvomi's mounted Modules directory, usually `/mnt/user/appdata/yuvomi/modules/`. The manifest should be at `modules/yuvomi-plus/module.json`. Keep the files readable by Yuvomi.
- **ZIP install** — Use the GitHub source archive directly for this build. Yuvomi v2.104.0 discovers the single module.json inside it and copies only the module folder. Alternatively, run `sh deploy/package.sh` and use the smaller `dist/yuvomi-plus.zip`. With web installation enabled, upload the ZIP under Settings → Modules → Add custom module. The Yuvomi environment switch is `MODULES_ALLOW_WEB_INSTALL=true`. Folder installs work without that switch.

Use one method. Back up any earlier preview folder before replacing it. Review and enable Yuvomi Plus under Active modules. Set the household role permissions, then add Cleaning today to the dashboard if desired. Open the HTTPS site and refresh the page after an update.

## Acceptance checks

1. Verify a signed-out request to the private HTTPS path `/api/extensions/yuvomi-plus/state` returns 401 once past any proxy access controls. A 404 or HTML page suggests the prefix is being stripped or sent to Yuvomi. A 502 suggests a network or container issue.
2. Sign in as an administrator. Open Yuvomi Plus in the sidebar and verify Zone Cleaning shows your saved plan or seven starter zones on a fresh setup. Confirm Backup & Restore appears under Settings → Modules → Yuvomi Plus for an administrator with write access. Verify mobile width, keyboard navigation, light and dark themes, and widget navigation.
3. Assign one room to two zones on the same weekday. Set a task to every other week. Use Preview week to check placement, then return to Today.
4. Use separate household accounts to finish different tasks. Refresh both pages. Check attribution, read-only restrictions and undo. If writes return 403, check module permissions, the exact origin and secure cookies.
5. Recreate the Plus container with the same mount. Confirm edits and history persist. Disable the module and verify the API refuses access. Enable it again and check the saved plan.

## Backup, upgrade and recovery

Stop Plus before copying the complete Plus data directory, including any SQLite side files. Keep backups private. Record the source commit and save the matching module folder, configuration and image. Yuvomi's own backup does not cover Plus.

For an upgrade, back up first, rebuild the image, recreate only Plus, replace the module using the same install method and repeat the acceptance checks. For rollback, stop Plus, preserve the failed directory separately, restore the matching backup into an empty directory with the original permissions, and run the earlier image and module together. Never open a newer schema with an older build.

To remove the integration, disable the module, remove its NPM location and stop the companion. Retain the data directory for recovery.
