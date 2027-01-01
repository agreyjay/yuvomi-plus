# Install Yuvomi Plus on Unraid

Use a test household first. The Unraid template works with an independent Nginx Proxy Manager (NPM) host. Keep the existing Yuvomi proxy host and add two custom locations for Plus. No additional hostname or public DNS entry is needed.

These examples use `192.0.2.10` for Unraid and `yuvomi.example.test` for the private HTTPS site. Substitute your own addresses. Choose **one** deployment method.

| Method | NPM forwards both paths to | Network requirement |
| --- | --- | --- |
| Unraid Docker tab (default) | `192.0.2.10:3334` | NPM can reach the Unraid private address |
| Docker Compose (alternative) | `yuvomi-plus:8080` | NPM and Plus share a user-defined Docker network |

## 1. Build the local image

From the Unraid terminal, use a temporary checkout for the build. Build the companion and install both modules from the same checkout. The example uses `main`. To test a pull request, substitute its branch name for `main`. Keep the source directory separate from the persistent SQLite data.

```sh
git clone --branch main --single-branch https://github.com/agreyjay/yuvomi-plus.git /tmp/yuvomi-plus
cd /tmp/yuvomi-plus
docker build -t yuvomi-plus:local .
```

Create a dedicated appdata directory. If it already exists, verify ownership and preserve its contents. The image runs as UID 1000. Use local storage with SQLite locking support, preferably a dedicated pool path. Keep this directory separate from Yuvomi's database and module files.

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

### Docker Compose alternative

The supplied Compose file keeps the shared network arrangement and publishes no host port. Use it when NPM can resolve `yuvomi-plus` on the same Docker network. Copy `.env.example` to `.env`, set `PROXY_NETWORK` to that network and `PLUS_DATA` to the host data directory. Set the other variables from the table. A Docker name in `YUVOMI_URL` works only when Plus can resolve and reach that name.

```sh
docker compose config --quiet
docker compose up -d --no-build --pull never
docker compose ps
```

## 3. Route the API in Nginx Proxy Manager

Edit the existing private HTTPS proxy host for Yuvomi. Keep its main destination unchanged. Under **Custom Locations**, add two entries using the column for your deployment.

| Field | Unraid Bridge | Shared network Compose |
| --- | --- | --- |
| Administration location | `/api/extensions/yuvomi-plus/` | `/api/extensions/yuvomi-plus/` |
| Zone Cleaning location | `/api/extensions/zone-cleaning/` | `/api/extensions/zone-cleaning/` |
| Scheme | `http` | `http` |
| Forward Hostname / IP | `192.0.2.10` | `yuvomi-plus` |
| Forward Port | `3334` or your chosen host port | `8080` |

Preserve the entire request path, Origin, cookies, Set-Cookie and both X-Plus-CSRF and X-Plus-Version headers. Allow HEAD for backup metadata and POST uploads up to 8 MiB for restore. Use no rewrite or cache. Retain the same private access restrictions on both locations. If NPM uses an access list, verify it applies to both locations. Keep all other requests, including module assets and login, routed to Yuvomi.

Direct IP access to the Yuvomi port bypasses these locations. Use the HTTPS hostname for Plus.

## 4. Install both modules

Choose one method below. Each module has its own manifest. Use the same revision as the companion. For GitHub or ZIP installation, enable `MODULES_ALLOW_WEB_INSTALL=true` in Yuvomi and use **Settings → Modules → Add custom module** once per module.

| Module | Repository folder | ZIP |
| --- | --- | --- |
| Yuvomi Plus | `modules/yuvomi-plus` | `dist/yuvomi-plus.zip` |
| Zone Cleaning | `modules/zone-cleaning` | `dist/zone-cleaning.zip` |

- **GitHub**. For a build from main, paste each folder URL separately. Use [Yuvomi Plus](https://github.com/agreyjay/yuvomi-plus/tree/main/modules/yuvomi-plus) and [Zone Cleaning](https://github.com/agreyjay/yuvomi-plus/tree/main/modules/zone-cleaning). For another branch or tag, use that revision's folder URLs.
- **ZIP**. Run `sh deploy/package.sh` in the checkout with zip and unzip installed. Upload the two archives separately.
- **Folder**. Copy both module folders into Yuvomi's mounted Modules directory, usually `/mnt/user/appdata/yuvomi/modules/`. Each folder must contain its own readable `module.json`. This method works with web installation disabled.

Review and enable both entries under **Settings → Modules → Active modules**. Configure household role permissions separately. Grant Zone Cleaning access to participating members and reserve Yuvomi Plus administration for administrators. Add **Cleaning today** to the dashboard if desired.

## Acceptance checks

1. From a signed-out session on the private HTTPS site, check that GET requests to `/api/extensions/zone-cleaning/state` and `/api/extensions/yuvomi-plus/backup` each return 401 after proxy access controls. A 404 or HTML page suggests an incorrect location or path rewrite. A 502 suggests a connectivity issue.
2. Sign in as an administrator with write access to both modules. Open **Zone Cleaning** in the sidebar and verify the seven starter zones. Confirm **Backup & Restore** appears under **Settings → Modules → Yuvomi Plus**. Yuvomi Plus has no sidebar item. Verify mobile width, keyboard navigation, light and dark themes, and widget navigation.
3. Assign one room to two zones on the same weekday. Set a task to every other week. Use Preview week to check placement, then return to Today.
4. Use separate household accounts to finish different tasks. Refresh both pages. Check attribution, read-only restrictions and undo. If writes return 403, check module permissions, the exact origin and secure cookies.
5. Recreate the Plus container with the same mount. Confirm edits and history persist. Disable Yuvomi Plus and verify Zone Cleaning still works while transfers are refused. Re-enable Yuvomi Plus, then disable Zone Cleaning and verify its data and online transfers are inaccessible. Re-enable both and check the saved plan.
6. Create a monthly routine linked to a room. Check it off under Today and confirm it leaves the outstanding list while remaining in Routines and History. Undo it from History and check that it returns.
7. In a disposable test household, download a JSON backup. Rename a room and complete a task. Restore the file, reopen Yuvomi Plus and confirm the original room name, routines and history are back.

## Backup and recovery

The companion stores its SQLite database at `/data/plus.sqlite`. With the default Unraid mount, the host file is `/mnt/user/appdata/yuvomi-plus/plus.sqlite`.

### JSON backup for testing

Use [Backup & Restore](../README.md#yuvomi-plus-backup-and-restore) to save and replace Plus data in the same household. Both modules must be enabled and the administrator needs write access to both. The service stays running. The file limit is 8 MiB.

### Offline backup and recovery

Stop Plus before copying the complete Plus data directory, including any SQLite side files. Keep backups private. Record the source commit and save the matching module folders, configuration and image. Yuvomi's own backup does not cover Plus.

To recover from a backup, stop Plus, preserve the failed directory separately, restore the matching backup into an empty directory with the original permissions, and start the matching companion image and both modules together. Verify the plan and history.

To remove the integration, disable both modules, remove both NPM locations and stop the companion. Retain the data directory for recovery.
