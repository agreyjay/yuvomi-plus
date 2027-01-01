# Install Yuvomi Plus on Unraid

Use a test household first. The Unraid template and Docker Compose both use Bridge networking with an independent Nginx Proxy Manager (NPM) host. Keep the existing Yuvomi proxy host and add two custom locations for Plus. No additional hostname or public DNS entry is needed.

These examples use `192.0.2.10` for Unraid and `yuvomi.example.test` for the private HTTPS site. Substitute your own addresses. Choose **one** deployment method.

Both methods publish container port `8080` on the Docker host. Check that the selected host port (default `3334`) is available. Restrict access to the NPM host using network or Docker-aware firewall rules. Keep the port off the public internet.

## 1. Get the companion image

Use `ghcr.io/agreyjay/yuvomi-plus:latest` on Linux amd64. Wait for the **publish** job in **Verify Plus** to succeed on main before the first pull.

GitHub initially creates the [container package](https://github.com/agreyjay/yuvomi-plus/pkgs/container/yuvomi-plus) as private. The owner can allow anonymous pulls by choosing **Package settings → Change visibility → Public** if the image is intended for public distribution. For private access, run `docker login ghcr.io -u YOUR_GITHUB_USERNAME` on the Docker host and enter a classic personal access token with `read:packages` and access to the package at the password prompt. Keep credentials out of the template and Compose file.

To check access and get the installation files, run the following in a fresh directory. The checkout supplies the template, Compose file and module folders. No local build is required.

```sh
docker pull ghcr.io/agreyjay/yuvomi-plus:latest
git clone --depth 1 https://github.com/agreyjay/yuvomi-plus.git
cd yuvomi-plus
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

1. From the checkout root, copy the [template](yuvomi-plus.xml) into Unraid's user templates.

   ```sh
   cp -i deploy/yuvomi-plus.xml /boot/config/plugins/dockerMan/templates-user/my-yuvomi-plus.xml
   ```

2. Under **Docker → Add Container**, select the user template **yuvomi-plus**. Use repository `ghcr.io/agreyjay/yuvomi-plus:latest` and network type **Bridge**.
3. Set **Plus API port** to `3334` or another available host port. Leave the container target at `8080/tcp`. Enter the settings above and apply.
4. Verify the mapping with `docker port yuvomi-plus 8080/tcp`.

### Docker Compose alternative

Copy [`.env.example`](../.env.example) to `.env` in the checkout and replace the sample addresses before starting the service. Use the settings in the table above and set the following values.

- `PLUS_BIND_IP` is the private IPv4 address of the Docker host running Plus, such as `192.0.2.10`. Use an address assigned to that host and reachable from NPM.
- `PLUS_PORT` defaults to `3334`. Use the same port in both NPM locations.
- `PLUS_DATA` is the host directory mounted at `/data`.

Set `YUVOMI_URL` to the Yuvomi server’s reachable LAN address and published port, such as `http://192.0.2.10:3333`. Compose uses the default Docker bridge and requires no shared network with NPM.

```sh
docker compose config --quiet
docker compose pull
docker compose up -d
docker compose port yuvomi-plus 8080
```

## 3. Route the API in Nginx Proxy Manager

From the NPM host, run `curl -fsS http://192.0.2.10:3334/health` with your own address and port. Expect `{"ok":true}`. This checks companion connectivity only.

Edit the existing private HTTPS proxy host for Yuvomi. Keep its main destination unchanged. Under **Custom Locations**, add both entries.

| Location | Scheme | Forward Hostname / IP | Forward Port |
| --- | --- | --- | --- |
| `/api/extensions/yuvomi-plus/` | `http` | `192.0.2.10` | `3334` |
| `/api/extensions/zone-cleaning/` | `http` | `192.0.2.10` | `3334` |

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

## Update the companion

- **Unraid**. For an existing local build, edit the container in Advanced View. Set **Repository** to `ghcr.io/agreyjay/yuvomi-plus:latest`, remove only `--pull=never` from **Extra Parameters**, and apply. Keep your data mount, network, ports and environment. For future updates use **Docker → Check for Updates** and apply the available update.
- **Compose**. Use the current Compose file with your existing settings. Run `docker compose pull && docker compose up -d`. To pin a published revision, set `PLUS_IMAGE=ghcr.io/agreyjay/yuvomi-plus:sha-<full-commit-SHA>` in `.env`. The same image reference works in Unraid's **Repository** field.

Back up before updating. Record the current image revision with `docker inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' yuvomi-plus` for a GHCR installation. Update changed module folders separately from the matching commit using step 4. A container update leaves Yuvomi's installed module files untouched.

### Module version checks

Update the companion before installing the Yuvomi Plus settings module. The existing administration proxy location covers `GET /api/extensions/yuvomi-plus/updates`. The companion needs outbound HTTPS to `raw.githubusercontent.com` for manual checks. No GitHub token or new proxy location is needed.

Open **Settings → Modules → Yuvomi Plus → For the household → Check for updates**. Verify the installed versions against **Active modules → Details**. Use **Copy install URL** and the GitHub method in step 4 to replace each web-installed module individually. Confirm the incoming version and enable the replacement. For manually copied modules, update the folder directly.

## Acceptance checks

1. From a signed-out session on the private HTTPS site, check that GET requests to `/api/extensions/zone-cleaning/state` and `/api/extensions/yuvomi-plus/backup` each return 401 after proxy access controls. A 404 or HTML page suggests an incorrect location or path rewrite. A 502 suggests a connectivity issue.
2. Sign in as an administrator with write access to both modules. Open **Zone Cleaning** in the sidebar and verify the seven starter zones. Confirm **Backup & Restore** appears under **Settings → Modules → Yuvomi Plus**. Yuvomi Plus has no sidebar item. Verify mobile width, keyboard navigation, light and dark themes, and widget navigation.
3. Assign one room to two zones on the same weekday. Set a task to every other week. Use Preview week to check placement, then return to Today.
4. Use separate household accounts to finish different tasks. Refresh both pages. Check attribution, read-only restrictions and undo. If writes return 403, check module permissions, the exact origin and secure cookies.
5. Recreate the Plus container with the same mount. Confirm edits and history persist. Disable Yuvomi Plus and verify Zone Cleaning still works while transfers are refused. Re-enable Yuvomi Plus, then disable Zone Cleaning and verify its data and online transfers are inaccessible. Re-enable both and check the saved plan.
6. Create a Biweekly routine linked to a room. Verify that its deadline is the Sunday of the following week. Check it off under Today and confirm it leaves the outstanding list while remaining in Routines and History. Undo it from History and check that it returns. Open Biweekly and add a second routine. Reorder the tasks, reload and verify the order within Biweekly. Check that the groups remain in frequency order.
7. In a disposable test household, download a JSON backup. Rename a room and complete a task. Restore the file, reopen Yuvomi Plus and confirm the original room name, routines and history are back.

## Backup and recovery

The companion stores its SQLite database at `/data/plus.sqlite`. With the default Unraid mount, the host file is `/mnt/user/appdata/yuvomi-plus/plus.sqlite`.

### JSON backup for testing

Use [Backup & Restore](../README.md#yuvomi-plus-backup-and-restore) to save and replace Plus data in the same household. Both modules must be enabled and the administrator needs write access to both. The service stays running. The file limit is 8 MiB.

### Offline backup and recovery

Stop Plus before copying the complete Plus data directory, including any SQLite side files. Keep backups private. Record the source commit and save the matching module folders, configuration and image. Yuvomi's own backup does not cover Plus.

To recover from a backup, stop Plus, preserve the failed directory separately, restore the matching backup into an empty directory with the original permissions, and start the matching companion image and both modules together. Verify the plan and history.

To remove the integration, disable both modules, remove both NPM locations and stop the companion. Retain the data directory for recovery.
