# Install on Unraid

Use a test household first. This build requires a local Docker image and matching module files. The examples use a private HTTPS hostname, an existing user-defined Docker network shared with Nginx Proxy Manager (NPM), and a persistent local filesystem for SQLite. No public DNS, new hostname or host port is needed.

## 1. Prepare the checkout

Download the branch archive from GitHub or clone this repository. Use the same revision for both the image and interface. Run the following from the extracted project root. Use a new, dedicated appdata directory. If it already exists, verify its owner and contents before proceeding.

```sh
mkdir -m 700 /mnt/user/appdata/yuvomi-plus && chown 1000:1000 /mnt/user/appdata/yuvomi-plus
docker build -t yuvomi-plus:local .
```

The Docker build compiles Go in a separate stage. The final image runs only the compiled binary as UID 1000. Keep this directory on local storage with SQLite locking support, preferably a dedicated pool path. Use the same path for the data mount below. Keep Plus data separate from Yuvomi's database and module directory.

## 2. Start one companion

Choose one method. NPM must resolve the container name `yuvomi-plus`. The companion must reach the existing Yuvomi server directly.

| Setting | Example | Meaning |
| --- | --- | --- |
| PUBLIC_ORIGIN | https://planner.example.test | Exact browser HTTPS origin, without trailing slash |
| YUVOMI_URL | http://yuvomi:3333 | Yuvomi's internal origin, without trailing slash. Use its actual container port or reachable private host and mapped port. |
| TZ | America/New_York | IANA time zone for the household |
| PLUS_DATA | /mnt/user/appdata/yuvomi-plus | Host directory mounted at /data |
| PROXY_NETWORK | proxy | Existing private Docker network used by NPM |

Set the internal address to the same upstream that NPM uses for Yuvomi. Verify it is reachable from the Plus container. Use a trusted network for the internal hop since Plus forwards the Yuvomi session cookie. Keep one Plus instance per database. Keep the image local.

### Unraid Docker tab

Copy [yuvomi-plus.xml](yuvomi-plus.xml) to `/boot/config/plugins/dockerMan/templates-user/my-yuvomi-plus.xml`. In Docker → Add Container select the user template, set Network Type to the existing NPM network, set the paths and variables above, and apply. Leave host ports unpublished. If Docker Manager requires pulling a registry image, use Compose instead.

### Docker Compose

With the Compose plugin available, copy `.env.example` to `.env` at the project root, edit it and run the following.

```sh
docker compose config --quiet
docker compose up -d --no-build --pull never
docker compose ps
```

The health check tests the listener only. It does not verify Yuvomi authentication.

## 3. Route the API in Nginx Proxy Manager

Edit the existing private HTTPS proxy host for Yuvomi. Leave the main destination unchanged. Add one Custom Location.

| Field | Value |
| --- | --- |
| Location | `/api/extensions/zone-cleaning/` |
| Scheme | `http` |
| Forward hostname | `yuvomi-plus` |
| Forward port | `8080` |

Preserve the entire request path, Origin, cookies, Set-Cookie and X-Plus-CSRF header. Use no rewrite or cache. Retain the same private access restrictions on the custom location. If NPM uses an access list, verify it actually applies to this location. Keep all other requests, including module assets and login, routed to Yuvomi.

Direct IP access to the Yuvomi port bypasses this location. Use the HTTPS hostname for Plus. No offline fallback or prototype data import is provided.

## 4. Install the interface

- **GitHub install** — With web installation enabled, use Add custom module and paste the GitHub URL of the matching branch or tag. For this review branch use `https://github.com/agreyjay/yuvomi-plus/tree/feature/go-zone-cleaning/modules/zone-cleaning`. The module installer copies only the interface. Build the server from the same revision.
- **Folder install** — Copy `modules/zone-cleaning` into Yuvomi's mounted Modules directory, usually `/mnt/user/appdata/yuvomi/modules/`. The manifest should be at `modules/zone-cleaning/module.json`. Keep the files readable by Yuvomi.
- **ZIP install** — Use the GitHub source archive directly for this build. Yuvomi v2.104.0 discovers the single module.json inside it and copies only the module folder. Alternatively, run `sh deploy/package.sh` and use the smaller `dist/zone-cleaning.zip`. With web installation enabled, upload the ZIP under Settings → Modules → Add custom module. The Yuvomi environment switch is `MODULES_ALLOW_WEB_INSTALL=true`. Folder installs work without that switch.

Use one method. Back up any earlier preview folder before replacing it. Review and enable Zone Cleaning under Active modules. Set the household role permissions, then add Cleaning today to the dashboard if desired. Open the HTTPS site and refresh the page after an update.

## Acceptance checks

1. Verify a signed-out request to the private HTTPS path `/api/extensions/zone-cleaning/state` returns 401 once past any proxy access controls. A 404 or HTML page suggests the prefix is being stripped or sent to Yuvomi. A 502 suggests a network or container issue.
2. Sign in as an administrator. Confirm seven zones and editable rooms. Verify mobile width, keyboard navigation, light and dark themes, and widget navigation.
3. Assign one room to two zones on the same weekday. Set a task to every other week. Use Preview week to check placement, then return to Today.
4. Use separate household accounts to finish different tasks. Refresh both pages. Check attribution, read-only restrictions and undo. If writes return 403, check module permissions, the exact origin and secure cookies.
5. Recreate the Plus container with the same mount. Confirm edits and history persist. Disable the module and verify the API refuses access. Enable it again and check the saved plan.

## Backup, upgrade and recovery

Stop Plus before copying the complete Plus data directory, including any SQLite side files. Keep backups private. Record the source commit and save the matching module folder, configuration and image. Yuvomi's own backup does not cover Plus.

For an upgrade, back up first, rebuild the image, recreate only Plus, replace the module using the same install method and repeat the acceptance checks. For rollback, stop Plus, preserve the failed directory separately, restore the matching backup into an empty directory with the original permissions, and run the earlier image and module together. Never open a newer schema with an older build.

To remove the integration, disable the module, remove its NPM location and stop the companion. Retain the data directory for recovery.
