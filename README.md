# Yuvomi Plus

Yuvomi Plus adds household tools to [Yuvomi](https://github.com/ulsklyc/yuvomi). Install two modules and run one shared companion.

| Module | Where to find it | Purpose |
| --- | --- | --- |
| Zone Cleaning | Sidebar → Zone Cleaning | Shared checklists, scheduling, history and the Cleaning today widget |
| Yuvomi Plus | Settings → Modules → Yuvomi Plus | Administrator module updates, backup and restore |

**Zone Cleaning 0.9.0 · Development build.** Targets Yuvomi v2.104.0. Use a test household until you have verified the proxy and both modules against your installation. Unraid and Compose pull the companion from GitHub Container Registry (GHCR).

[Installation and recovery](deploy/README.md) · [Yuvomi extension contract](https://github.com/ulsklyc/yuvomi/blob/v2.104.0/MODULES.md)

The [Unraid template](deploy/yuvomi-plus.xml) and [Docker Compose](compose.yaml) both use Bridge networking. External Nginx Proxy Manager forwards both API paths to the Docker host’s private IP on TCP port `3334` by default. Set `PLUS_BIND_IP` to that host IP when using Compose.

## Features

### Zone Cleaning

**Today** groups due tasks by zone and room. Switch between Everyone and Mine, or select One Thing to work through the list one item at a time. Mine includes unassigned tasks. The dashboard widget shows progress and the next task when loaded.

**Zones** starts with seven editable weekday examples. An administrator can change the plan, share a room across zones, duplicate a room as an unassigned copy or move tasks between rooms. Removing a zone keeps its rooms. Deleting a room removes its tasks from every zone after confirmation.

**Routines** shows a completion count for each frequency in use, from Weekly through Annual. Select a group to see all its tasks, including completed ones. Administrators can use ↑ and ↓ to change the shared order within a group.

Use **+ Routine** to add a name, notes, an optional room and household assignments. Inside a group, the frequency defaults to that group. A room link gives context without restricting the routine to the room’s weekdays. Removing a room keeps its routines and clears the link.

| Frequency | Complete once during |
| --- | --- |
| Weekly | Monday through Sunday |
| Biweekly | Two weeks from Monday through the second Sunday, starting the week you select Biweekly |
| Monthly | One calendar month |
| Quarterly | January–March, April–June, July–September or October–December |
| Semiannual | January–June or July–December |
| Annual | January–December |

A new routine is available immediately. Complete it any day in the household period. Each task in the group shows the last completion and the current deadline or next availability. Changing frequency counts the last completion if it falls inside the new period. A missed period never creates extra work.

Today shows outstanding routines in a collapsible list below the zone checklist, earliest deadline first. Mine includes your assignments and unassigned routines. Completed routines stay in Routines and History. Daily progress and Preview week count zone tasks separately. The widget shows the number of remaining routines alongside zone progress.

**History** records the room and task names at completion and the person who finished the work. Members can undo their own completions today. Administrators can undo any completion today. The latest 500 active completions and all of today's completions are available in the interface. Earlier events remain in SQLite.

#### How weekdays work

A room inherits the union of its zones' weekdays. An empty task weekday selection inherits all of them. Selecting weekdays restricts the task to the intersection. For example, if Kitchen is in Monday and Thursday zones, selecting Thursday for the microwave makes it appear only on Thursday.

- Every occurrence means every eligible day. Intervals of two, three or four weeks use Monday as the week boundary and start in the week the interval is set.
- Sharing a room between two Monday zones shows a task once, under the first matching zone. Reordering changes its placement. A completion belongs to the task and household day.
- The next occurrence starts fresh. Missed tasks never accumulate. Schedule changes affect eligibility immediately and leave past records intact.
- Preview week is read-only. No appointment times, countdowns, calendar entries or Yuvomi Tasks records are created.

## Check for module updates

Open **Settings → Modules → Yuvomi Plus → For the household** and select **Check for updates**. An administrator with write access to Yuvomi Plus can compare Yuvomi’s installed versions with the versions on the repository’s main branch. The check covers Yuvomi Plus and Zone Cleaning, including installed but disabled modules. It compares numeric versions, so changes without a version bump will not appear as updates.

The companion requests two public manifests from `raw.githubusercontent.com` only when asked. No household data, credentials or installed versions go to GitHub. An unavailable manifest leaves the other result usable. The checker never downloads executable code or changes your installation.

Use **Copy install URL** for the desired module and paste it into **Settings → Modules → Add custom module**. Check the incoming version, confirm replacement and re-enable the module. The URL follows main, so review the version again at install time. Update the companion through Unraid or Compose separately.

## Yuvomi Plus backup and restore

Enable both modules and sign in as an administrator with write access to both. Open **Settings → Modules → Yuvomi Plus → For the household**. The direct path is `/settings/modules/ext/yuvomi-plus`.

1. Choose **Download backup** before testing. Keep the unencrypted JSON file private.
2. Make your test changes.
3. Select the original file, choose **Restore backup** and confirm replacement. Reopen Zone Cleaning.

The file includes the plan, routines, assignments, schedule anchors and every completion and undo. It excludes Yuvomi accounts, sessions, permissions and dashboard settings. Use only trusted files from the same household at the same public origin. Member IDs are preserved. The checksum detects accidental changes and cannot prove who created a file.

Restore replaces all Plus data in one transaction. Changes made while confirming cancel the restore. There is no automatic undo or server-side copy. Download another backup first if you want to keep changes. The limit is 8 MiB. For larger backups or upgrades use the [offline recovery procedure](deploy/README.md#offline-backup-and-recovery).

## Architecture

**One product, one repository, one companion container, one SQLite database and one backup system. Each feature registers independently in Yuvomi.**

Each household has one SQLite database at `/data/plus.sqlite` in the companion container. Each feature owns its tables and contributes its data to the shared backup.

| Zone Cleaning table | Contents |
| --- | --- |
| `cleaning_plan` | One revisioned JSON document containing zones, rooms, tasks, routines, assignments and schedules |
| `cleaning_events` | One row per completion or undo, including the household day, task, room and person |

Each module has its own permissions and enable switch. Disabling Yuvomi Plus hides the settings sheet and blocks online backup and restore. Zone Cleaning continues to work. Disabling Zone Cleaning blocks its API and online transfers of its data. Both switches preserve stored records.

| Module ID | Permission | Same-origin API prefix |
| --- | --- | --- |
| `yuvomi-plus` | `ext:yuvomi-plus` | `/api/extensions/yuvomi-plus/` |
| `zone-cleaning` | `ext:zone-cleaning` | `/api/extensions/zone-cleaning/` |

The proxy routes both prefixes to the same companion. The service checks the session, permissions and enabled module list against Yuvomi on each request. A session-bound cookie/header pair and HTTPS origin check protect writes. Only Yuvomi admins with write access can change the plan. Members with write access can complete any due task. Assignment guides the Mine filter.

A Go 1.26 service uses the standard HTTP library and a pure-Go SQLite driver. It calculates the current week and the next four weeks in the household time zone. Today, the dashboard, preview and completion API use that same schedule. The plan uses a revision to detect conflicting edits. Per-task events protect independent completions and retries. A stale save prompts a reload. Check the latest version before reapplying edits. Visible pages refresh every 30 seconds and on focus, except during editing.

## Companion images

After both verification jobs pass on a push to `main`, GitHub Actions publishes the tested Linux amd64 companion to [GHCR](https://github.com/agreyjay/yuvomi-plus/pkgs/container/yuvomi-plus). Pull requests and manual verification runs never publish. Only the publishing job gets package write access via the built-in GitHub token.

- `ghcr.io/agreyjay/yuvomi-plus:latest` tracks the verified main branch for Unraid and Compose.
- `ghcr.io/agreyjay/yuvomi-plus:sha-<full-commit-SHA>` selects a specific published build.

The image contains the companion service. Install and update the two Yuvomi modules separately. See [registry access and updates](deploy/README.md#1-get-the-companion-image).

## Development

Use Go 1.26, a C compiler for the race detector and Chrome for the browser integration test. Packaging uses a POSIX shell, zip and unzip. Run from the checkout root.

```sh
go mod download
go mod verify
go vet ./...
go test -race -v ./...
CGO_ENABLED=0 go build -o /tmp/yuvomi-plus ./server
sh deploy/package.sh
docker build -t yuvomi-plus:local .
```

Packaging produces `dist/yuvomi-plus.zip` and `dist/zone-cleaning.zip`. Install each ZIP separately. Use the matching service from the same commit. To run the service outside Docker, set `TZ`, `PUBLIC_ORIGIN`, `YUVOMI_URL` and an absolute writable `DATA_FILE`, then run `go run ./server`. Keep port 8080 private to the proxy. Use disposable test data.

Tests use temporary SQLite databases and a local HTTP fixture standing in for Yuvomi. They cover calendar periods, weekday boundaries, shared rooms, concurrent writes, authorization, retries, restart and backup restoration. The browser test uses both modules and the dashboard widget against the fixture and skips when google-chrome is absent. The [deployment checklist](deploy/README.md#acceptance-checks) covers checks that need real infrastructure.

## Project resources

- [Agent guidance](AGENTS.md)
- [MIT license](LICENSE)
