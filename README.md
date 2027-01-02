# Yuvomi Plus

Yuvomi Plus adds household tools to [Yuvomi](https://github.com/ulsklyc/yuvomi). Install three modules and run one shared companion.

| Module | Where to find it | Purpose |
| --- | --- | --- |
| Yuvomi Plus | Settings → Modules → Yuvomi Plus | Administrator module updates, backup and restore |
| Zone Cleaning | Sidebar → Zone Cleaning | Shared checklists, scheduling, history and the Cleaning today widget |
| Expenses | Sidebar → Expenses | Recurring bills, subscriptions, categories and a six-month outlook |

**Yuvomi Plus 0.10.0 · Zone Cleaning 0.11.0 · Expenses 0.3.0** Targets Yuvomi v2.104.0. Use a test household until you have verified the proxy and all three modules against your installation. Unraid and Compose pull the companion from GitHub Container Registry (GHCR).

[Installation and recovery](deploy/README.md) · [Yuvomi extension contract](https://github.com/ulsklyc/yuvomi/blob/v2.104.0/MODULES.md)

The [Unraid template](deploy/yuvomi-plus.xml) and [Docker Compose](compose.yaml) both use Bridge networking. External Nginx Proxy Manager forwards all three API paths to the Docker host’s private IP on TCP port `3334` by default. Set `PLUS_BIND_IP` to that host IP when using Compose.

## Features

### Yuvomi Plus

Open **Settings → Modules → Yuvomi Plus → For the household** to [check for updates](#check-for-module-updates) or [back up and restore household data](#yuvomi-plus-backup-and-restore).

### Zone Cleaning

Open the blue Zone Cleaning icon in the sidebar. Update the companion before the modules. See [matching versions](#matching-versions).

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

Under **Limit to selected weekdays**, leave every day clear to allow any day, or select the days when you can complete the routine. Existing routines keep their schedules. For example, a monthly routine limited to Fridays can be completed on any Friday, once for the whole month. The deadline is the last Friday, and the next period opens on the first Friday of the following month.

The Routines tab keeps every task visible, with completion disabled on other days. Each task in the group shows the last completion and the current deadline or next availability. Changing frequency counts the last completion if it falls inside the new period. A missed period never creates extra work.

Today shows outstanding routines eligible today in a collapsible list below the zone checklist, earliest deadline first. Mine includes your assignments and unassigned routines. Completed routines stay in Routines and History. Daily progress and Preview week count zone tasks separately. The widget shows the number of routines still available today alongside zone progress.

**History** records the room and task names at completion and the person who finished the work. Members can undo their own completions today. Administrators can undo any completion today. The latest 500 active completions and all of today's completions are available in the interface. Earlier events remain in SQLite.

#### How weekdays work

A room inherits the union of its zones' weekdays. An empty task weekday selection inherits all of them. Selecting weekdays restricts the task to the intersection. For example, if Kitchen is in Monday and Thursday zones, selecting Thursday for the microwave makes it appear only on Thursday.

- Every occurrence means every eligible day. Intervals of two, three or four weeks use Monday as the week boundary and start in the week the interval is set.
- Sharing a room between two Monday zones shows a task once, under the first matching zone. Reordering changes its placement. A completion belongs to the task and household day.
- The next occurrence starts fresh. Missed tasks never accumulate. Schedule changes affect eligibility immediately and leave past records intact.
- Preview week is read-only. No appointment times, countdowns, calendar entries or Yuvomi Tasks records are created.

### Expenses

**Overview** shows the full amounts due in the selected household month, split between bills and subscriptions. Select a bar to jump to that month. The six-month chart includes the selected month and the following five months. Its average is the sum of those six monthly totals divided by six. The payment schedule lists due dates in order.

Look for the green Expenses icon in the sidebar. **Bills** and **Subscriptions** sort A–Z by company and list company, category, frequency, next due date and amount. Their monthly averages divide each recurring amount by its period in months. These lists use today's household date even if you browse a different month on Overview.

Administrators with Expenses write access can add, edit and delete schedules. Other users granted Expenses access can see all amounts and categories. Select a company to edit the whole schedule. Editing or deleting a schedule changes earlier projections too. Expenses tracks scheduled amounts only. It has no income, accounts, budgets or payment ledger. Use Yuvomi’s Budget to compare income with spending. Use Expenses to see what goes out each month.

| Field | Behavior |
| --- | --- |
| Amount | USD 0.01 to 999,999.99, stored in cents |
| Period | Monthly, every two months, quarterly or annual |
| First due month | Starts the cycle. For example, quarterly from November repeats in February, May and August. |
| Day due | 1–31. A shorter month uses its last day, then the selected day resumes. |

**Categories** and category menus sort A–Z. The starter categories are Entertainment, Fitness, Home, Insurance, Internet, Other, Software and Utilities. Bills and subscriptions share them. Add categories from the tab or while entering an expense. Select **Edit** beside a category to rename it or choose from 20 icons. Changes apply to every linked expense. Categories from older backups keep their original default icons. Removing a category in use requires choosing where to move its expenses. At least one category must remain. A fresh household has no sample charges.

## Check for module updates

Open **Settings → Modules → Yuvomi Plus → For the household** and select **Check for updates**. An administrator with write access to Yuvomi Plus can compare Yuvomi’s installed versions with the versions on the repository’s main branch. The check covers Yuvomi Plus, Zone Cleaning and Expenses, including installed but disabled modules. It compares numeric versions, so changes without a version bump will not appear as updates.

The companion requests three public manifests from `raw.githubusercontent.com` only when asked. No household data, credentials or installed versions go to GitHub. An unavailable manifest leaves the other result usable. The checker never downloads executable code or changes your installation.

Use **Copy install URL** for the desired module and paste it into **Settings → Modules → Add custom module**. Check the incoming version, confirm replacement and re-enable the module. The URL follows main, so review the version again at install time. Update the companion through Unraid or Compose separately.

## Matching versions

The companion and each module update separately, so Zone Cleaning and Expenses compare versions with the companion before saving. Each feature has a contract number that changes only when its saved data changes, so most updates keep working together.

If the numbers differ, the page stays readable, pauses changes and says which part to update. The companion also refuses the save itself. Modules released before this check keep working until a contract number changes. A module from this release onward needs a companion from this release or later, so update the companion first.

## Yuvomi Plus backup and restore

Sign in as an administrator with write access to Yuvomi Plus and to each feature you want to include. Open **Settings → Modules → Yuvomi Plus → For the household**. The direct path is `/settings/modules/ext/yuvomi-plus`.

1. Choose **Download backup** before testing. The message names the features in the file. Keep the unencrypted JSON file private.
2. Make your test changes.
3. Select the original file, choose **Restore backup** and confirm replacement. Reopen the feature pages.

A backup holds the features that are turned on and that you can change. Others are left out, and restoring never touches them. If a file contains a feature that is turned off or read-only for you, the confirmation says it will be skipped.

The file includes the cleaning plan, routines, assignments, schedule anchors, every completion and undo, expense categories and recurring schedules. It excludes Yuvomi accounts, sessions, permissions and dashboard settings. Use only trusted files from the same household. Member IDs are preserved. If your Yuvomi address has changed, the confirmation shows the earlier address and asks you to check that it was yours. The checksum covers the saved data itself, so files stay valid when Plus is updated. It detects accidental changes and cannot prove who created a file. Each feature’s data carries its own version. A file this version cannot read, such as one from a newer companion, is refused with a request to update.

New backups use format v3. Files in v1 and v2 still restore. Everything restored is replaced in one transaction. A v1 backup contains only Zone Cleaning, so it leaves Expenses unchanged. Changes made while confirming cancel the restore. There is no automatic undo. Download another backup first if you want to keep changes. The limit is 8 MiB. For larger backups use the [offline recovery procedure](deploy/README.md#offline-backup-and-recovery).

## Architecture

**One product, one repository, one companion container, one SQLite database and one backup system. Each feature registers independently in Yuvomi.**

Each household has one SQLite database at `/data/plus.sqlite` in the companion container. Each feature owns its tables and contributes its data to the shared backup. Before a companion update changes the database, it saves a copy beside it.

The companion’s built-in features are listed in [`server/feature.go`](server/feature.go). To add one, create its module folder, write its server file and add it to that list. Routing, access checks, database upgrades, backup, update checks and packaging then include it. Each feature still needs its own proxy location.

| SQLite table | Contents |
| --- | --- |
| `cleaning_plan` | One revisioned JSON document containing zones, rooms, tasks, routines, assignments and schedules |
| `cleaning_events` | One row per completion or undo, including the household day, task, room and person |
| `expense_categories` | Stable category IDs, unique names and optional icon keys |
| `expense_items` | Company, type, amount in cents, category ID, recurrence and first due month |
| `expense_revision` | Expense edit counter used by saves and restore confirmation |

Each module has its own permissions and enable switch. Disabling administration leaves both features usable. Disabling a feature blocks its API and leaves it out of online backups and restores. All switches preserve stored records.

Expenses uses one row per recurring item. Foreign keys link items to stable category IDs. An index on category ID supports reassignment. Changes update individual rows and check an independent revision, so a concurrent edit cannot silently overwrite another change. The client calculates dates from the household calendar without storing monthly copies. This first version loads the household list as a unit, with limits of 5,000 schedules and 250 categories.

| Module ID | Permission | Same-origin API prefix |
| --- | --- | --- |
| `yuvomi-plus` | `ext:yuvomi-plus` | `/api/extensions/yuvomi-plus/` |
| `zone-cleaning` | `ext:zone-cleaning` | `/api/extensions/zone-cleaning/` |
| `expenses` | `ext:expenses` | `/api/extensions/expenses/` |

The proxy routes all three prefixes to the same companion. The service checks the session, permissions and enabled module list against Yuvomi and reuses the answers for up to five seconds, so a sign-out or permission change can take that long to apply. A session-bound cookie/header pair and HTTPS origin check protect writes. Only Yuvomi admins with write access can change the plan. Members with write access can complete any due task. Assignment guides the Mine filter.

A Go 1.26 service uses the standard HTTP library and a pure-Go SQLite driver. It calculates the current week and the next four weeks in the household time zone. Today, the dashboard, preview and completion API use that same schedule. The plan uses a revision to detect conflicting edits. Per-task events protect independent completions and retries, so members can keep checking off tasks while an administrator edits the plan. A stale save prompts a reload. Check the latest version before reapplying edits. Visible pages refresh every 30 seconds and on focus, except during editing.

## Companion images

After both verification jobs pass on a push to `main`, GitHub Actions publishes the tested Linux amd64 companion to [GHCR](https://github.com/agreyjay/yuvomi-plus/pkgs/container/yuvomi-plus). Pull requests and manual verification runs never publish. Only the publishing job gets package write access via the built-in GitHub token.

- `ghcr.io/agreyjay/yuvomi-plus:latest` tracks the verified main branch for Unraid and Compose.
- `ghcr.io/agreyjay/yuvomi-plus:sha-<full-commit-SHA>` selects a specific published build.

The image contains the companion service. Install and update the three Yuvomi modules separately. See [registry access and updates](deploy/README.md#1-get-the-companion-image).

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

Packaging produces `dist/yuvomi-plus.zip`, `dist/zone-cleaning.zip` and `dist/expenses.zip`. Install each ZIP separately. Use the matching service from the same commit. To run the service outside Docker, set `TZ`, `PUBLIC_ORIGIN`, `YUVOMI_URL` and an absolute writable `DATA_FILE`, then run `go run ./server`. Keep port 8080 private to the proxy. Use disposable test data.

Tests use temporary SQLite databases and a local HTTP fixture standing in for Yuvomi. They cover calendar periods, weekday boundaries, shared rooms, concurrent writes, authorization, retries, restart and backup restoration. The browser test uses all three modules and the dashboard widget against the fixture and skips when google-chrome is absent. The [deployment checklist](deploy/README.md#acceptance-checks) covers checks that need real infrastructure.

## Project resources

- [Agent guidance](AGENTS.md)
- [MIT license](LICENSE)
