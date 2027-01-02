# Install Yuvomi Plus on Unraid

Use a test household first. The Unraid template and Docker Compose both use Bridge networking with an independent Nginx Proxy Manager (NPM) host. Keep the existing Yuvomi proxy host and add three custom locations for Plus. No additional hostname or public DNS entry is needed.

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
- `PLUS_PORT` defaults to `3334`. Use the same port in all three NPM locations.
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

Edit the existing private HTTPS proxy host for Yuvomi. Keep its main destination unchanged. Under **Custom Locations**, add all three entries.

| Location | Scheme | Forward Hostname / IP | Forward Port |
| --- | --- | --- | --- |
| `/api/extensions/yuvomi-plus/` | `http` | `192.0.2.10` | `3334` |
| `/api/extensions/zone-cleaning/` | `http` | `192.0.2.10` | `3334` |
| `/api/extensions/expenses/` | `http` | `192.0.2.10` | `3334` |

Preserve the entire request path, Origin, cookies, Set-Cookie and the X-Plus-CSRF, X-Plus-Version, X-Plus-Contract, X-Plus-Features and X-Plus-Origin headers. Allow HEAD for backup metadata and POST uploads up to 8 MiB for restore. Use no rewrite or cache. Retain the same private access restrictions on all three locations. If NPM uses an access list, verify it applies to all three locations. Keep all other requests, including module assets and login, routed to Yuvomi.

Direct IP access to the Yuvomi port bypasses these locations. Use the HTTPS hostname for Plus.

## 4. Install all three modules

Choose one method below. Each module has its own manifest. Use the same revision as the companion. For GitHub or ZIP installation, enable `MODULES_ALLOW_WEB_INSTALL=true` in Yuvomi and use **Settings → Modules → Add custom module** once per module.

| Module | Repository folder | ZIP |
| --- | --- | --- |
| Yuvomi Plus | `modules/yuvomi-plus` | `dist/yuvomi-plus.zip` |
| Zone Cleaning | `modules/zone-cleaning` | `dist/zone-cleaning.zip` |
| Expenses | `modules/expenses` | `dist/expenses.zip` |

- **GitHub**. For a build from main, paste each folder URL separately. Use [Yuvomi Plus](https://github.com/agreyjay/yuvomi-plus/tree/main/modules/yuvomi-plus), [Zone Cleaning](https://github.com/agreyjay/yuvomi-plus/tree/main/modules/zone-cleaning) and [Expenses](https://github.com/agreyjay/yuvomi-plus/tree/main/modules/expenses). For another branch or tag, use that revision's folder URLs.
- **ZIP**. Run `sh deploy/package.sh` in the checkout with zip and unzip installed. Upload the three archives separately.
- **Folder**. Copy all three module folders into Yuvomi's mounted Modules directory, usually `/mnt/user/appdata/yuvomi/modules/`. Each folder must contain its own readable `module.json`. This method works with web installation disabled.

Review and enable all three entries under **Settings → Modules → Active modules**. Configure household role permissions separately. Grant Zone Cleaning access to participating members and reserve Yuvomi Plus administration for administrators. Grant Expenses access only to members who may view all household amounts. Only administrators with write access can change them. Add **Cleaning today** to the dashboard if desired.

## Updating to per-feature backup

1. [Update the companion](#update-the-companion) first. The database schema stays at 3.
2. Replace and enable **Yuvomi Plus** 0.10.0 using step 4. Zone Cleaning and Expenses are unchanged.

Until Yuvomi Plus is updated, its page doesn't say which features a download contains, and it can't restore a file from an earlier address. A companion from before this update reports a file with only one feature as invalid.

## Updating to the version check and backup format v3

1. [Update the companion](#update-the-companion) first. The database schema stays at 3, and installed modules keep working.
2. Replace and enable **Yuvomi Plus** 0.9.0 or later, **Zone Cleaning** 0.11.0 and **Expenses** 0.3.0 using step 4. With an older companion, the two feature pages stay readable and pause changes.
3. Download a fresh backup. Older v1 and v2 files still restore.

Yuvomi Plus 0.8.0 reports a v3 file as invalid, so update that module before restoring one. An older companion cannot restore v3 files. Keep a v2 file or an [offline backup](#offline-backup-and-recovery) if you may need to go back.

## Updating Expenses from 0.1.0

Take an [offline backup](#offline-backup-and-recovery), then [update the companion](#update-the-companion) before replacing and enabling the current **Expenses**. SQLite schema 3 adds an icon column to existing categories and preserves their IDs and assignments. Older v2 JSON backups still work. Keep the existing proxy locations and data mapping. Rollback requires the previous image, matching modules and the pre-upgrade data directory.

## Adding Expenses to an existing installation

1. Download a Plus backup. Stop the companion and take an [offline copy](#offline-backup-and-recovery) of its entire data directory before updating. Record the current image and module versions.
2. Add the Expenses proxy location in step 3 to the same upstream as Zone Cleaning. Keep both existing locations.
3. Update the companion using the instructions below. Keep the existing `/data` mapping. On startup SQLite schema 1 upgrades to 3 in one transaction, adding only Expenses tables and an index. Existing cleaning tables stay intact. Check the health endpoint and container logs before continuing.
4. Replace and enable **Yuvomi Plus** and **Zone Cleaning** and install and enable **Expenses** using step 4. Grant permissions. Online backup includes each feature that is enabled with administrator write access.
5. Verify the existing cleaning plan and history. Check Expenses and download a fresh backup. For rollback, stop the container and restore the complete pre-upgrade data directory together with the old image and matching modules. An older image cannot open schema 3.

## Update the companion

- **Unraid**. For an existing local build, edit the container in Advanced View. Set **Repository** to `ghcr.io/agreyjay/yuvomi-plus:latest`, remove only `--pull=never` from **Extra Parameters**, and apply. Keep your data mount, network, ports and environment. For future updates use **Docker → Check for Updates** and apply the available update.
- **Compose**. Use the current Compose file with your existing settings. Run `docker compose pull && docker compose up -d`. To pin a published revision, set `PLUS_IMAGE=ghcr.io/agreyjay/yuvomi-plus:sha-<full-commit-SHA>` in `.env`. The same image reference works in Unraid's **Repository** field.

Back up before updating. Record the current image revision with `docker inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' yuvomi-plus` for a GHCR installation. Update changed module folders separately from the matching commit using step 4. A container update leaves Yuvomi's installed module files untouched.

### Module version checks

Update the companion before installing the Yuvomi Plus settings module. The existing administration proxy location covers `GET /api/extensions/yuvomi-plus/updates`. The companion needs outbound HTTPS to `raw.githubusercontent.com` for manual checks. No GitHub token or new proxy location is needed.

If the check is not found, open `/api/extensions/yuvomi-plus/updates` on your HTTPS Yuvomi address while signed in. The answer shows what to fix.

| Response | Meaning |
| --- | --- |
| `{"error":"Not found.","code":404}` | Yuvomi answered. Add or correct the Yuvomi Plus proxy location in step 3, and avoid opening Yuvomi by its direct IP address. |
| `{"status":404}` | An older companion answered. [Update it](#update-the-companion). |
| `{"status":403}` | The current companion answered. This is expected when opening the address directly. |

Open **Settings → Modules → Yuvomi Plus → For the household → Check for updates**. Verify the installed versions against **Active modules → Details**. Use **Copy install URL** and the GitHub method in step 4 to replace each web-installed module individually. Confirm the incoming version and enable the replacement. For manually copied modules, update the folder directly.

## Acceptance checks

1. From a signed-out session on the private HTTPS site, check that GET requests to `/api/extensions/yuvomi-plus/backup`, `/api/extensions/zone-cleaning/state` and `/api/extensions/expenses/state` each return 401 after proxy access controls. A 404 or HTML page suggests an incorrect location or path rewrite. A 502 suggests a connectivity issue.
2. Sign in as an administrator with write access to all three modules. Check the blue **Zone Cleaning** sidebar icon and open the page and verify the seven starter zones. Confirm **Backup & Restore** appears under **Settings → Modules → Yuvomi Plus**. Yuvomi Plus has no sidebar item. Verify mobile width, keyboard navigation, light and dark themes, and widget navigation.
3. Assign one room to two zones on the same weekday. Set a task to every other week. Use Preview week to check placement, then return to Today.
4. Use separate household accounts to finish different tasks. Refresh both pages. Check attribution, read-only restrictions and undo. If writes return 403, check module permissions, the exact origin and secure cookies.
5. Recreate the Plus container with the same mount. Confirm edits and history persist. Disable Yuvomi Plus and verify Zone Cleaning still works while transfers are refused. Re-enable Yuvomi Plus, then disable Zone Cleaning. Verify its data is inaccessible and a downloaded backup names only Expenses. Re-enable both and check the saved plan.
6. Create a Biweekly routine linked to a room. Verify that its deadline is the Sunday of the following week. Check it off under Today and confirm it leaves the outstanding list while remaining in Routines and History. Undo it from History and check that it returns. Open Biweekly and add a second routine. Reorder the tasks, reload and verify the order within Biweekly. Check that the groups remain in frequency order. Limit the second routine to a weekday other than today. Verify it stays visible in Biweekly with completion disabled and disappears from Today and the widget count. Clear the selection and verify it returns.
7. In a disposable household, add a quarterly bill and a monthly subscription. Check the totals and try a due day of 31 in February. Move both to a new category. Rename it and change its icon. Verify both lists reflect the changes and sort by company. Remove the category with reassignment and verify the amounts. Check that a read-only user cannot edit. Disable Expenses and verify Zone Cleaning still works and a downloaded backup names only Zone Cleaning. Re-enable Expenses.
8. Download a JSON backup. Rename a room, complete a task and change a subscription. Restore the file and verify both features, including categories and history.

## Backup and recovery

The companion stores its SQLite database at `/data/plus.sqlite`. With the default Unraid mount, the host file is `/mnt/user/appdata/yuvomi-plus/plus.sqlite`.

### JSON backup for testing

Use [Backup & Restore](../README.md#yuvomi-plus-backup-and-restore) to save and replace Plus data in the same household. It includes each feature that is enabled with administrator write access. Restoring replaces only the features in the file. The service stays running. The file limit is 8 MiB.

### Automatic copy before an upgrade

When a companion update changes the database schema, startup first saves the old database beside it as `plus.sqlite.schema-<old version>.bak`. A later upgrade from the same schema replaces that copy. If the copy can't be saved, for example because the disk is full, the companion stops without changing the database and logs the reason.

To go back, stop Plus and move `plus.sqlite` and any SQLite side files to another folder. Rename the copy to `plus.sqlite` and start the earlier image with its matching modules. Changes made after the upgrade are not in the copy. It sits on the same disk, so it doesn't replace an offline backup. Delete it once you no longer need it.

### Offline backup and recovery

Stop Plus before copying the complete Plus data directory, including any SQLite side files. Keep backups private. Record the source commit and save the matching module folders, configuration and image. Yuvomi's own backup does not cover Plus.

To recover from a backup, stop Plus, preserve the failed directory separately, restore the matching backup into an empty directory with the original permissions, and start the matching companion image and all three modules together. Verify the plan and history.

To remove the integration, disable all three modules, remove all three NPM locations and stop the companion. Retain the data directory for recovery.
