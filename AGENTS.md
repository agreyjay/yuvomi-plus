# Working on Yuvomi Plus

These instructions apply throughout this repository. Read [README.md](README.md) for the project scope, accepted behavior and development commands. Check for more specific guidance in the directories you change.

## Before making changes

- Read the request, inspect the current branch and working changes, and preserve unrelated work. Keep changes focused on the requested outcome.
- Distinguish confirmed requirements from proposals. The prototype illustrates a workflow. Its sample data, screen layout and storage choices are disposable.
- For design reviews, explain tradeoffs and leave implementation for an implementation request. Record consequential decisions in the repository when settled.
- Work within this repository. Use upstream Yuvomi as a read-only reference. Use disposable fixtures for testing. Leave live households, proxies and deployments alone unless the user requests work on them.

## Project boundaries

- Use Go for the companion service. Keep the browser module compatible with Yuvomi's native extension loader. Use GitHub-hosted runners for CI.
- Zone Cleaning uses weekday assignments, optional task restrictions and one-to-four-week intervals. Routines use household calendar periods independently of zone weekdays. Keep times, countdowns and calendar integration out of this module.
- Preserve Yuvomi upgrades. Use the [extension contract for the target version](https://github.com/ulsklyc/yuvomi/blob/v2.104.0/MODULES.md) and documented APIs. Never patch Yuvomi core, open its database or hide Plus data in unrelated modules.
- Keep deployment details configurable. Use fictional hosts and sample data in examples. Keep credentials, session cookies, household data, database files and local environment files out of Git and logs.

## Architecture

**One product, one repository, one companion container, one SQLite database and one backup system. Each feature registers independently in Yuvomi.**

- Keep shared administration in Yuvomi Plus (`yuvomi-plus`), with a household settings sheet and no sidebar entry. Zone Cleaning (`zone-cleaning`) owns its sidebar entry and widget. Expenses (`expenses`) owns a separate sidebar entry for recurring bills, subscriptions and shared categories. Expenses looks only at the money going out each month, while Yuvomi's Budget also covers income. Keep income, accounts and budgeting outside this feature. Store money as integer cents and use household calendar months. Give each feature its own manifest, permissions, API prefix and installable ZIP. Add features only when requested. Document fresh installs.
- Run all features in one companion container. Share session checks, persistence and scheduling where needed. Keep each feature's rules and tests together. List each feature in `server/feature.go` and keep everything else about it in its own file, so shared code names a feature only to read old backups. Avoid building a plugin framework for hypothetical tools.
- Store Plus data in one shared SQLite database per household. Give each feature its own table prefix, such as `cleaning_plan` and `cleaning_events` for Zone Cleaning. Choose a storage layout that fits how the feature reads and updates its data.
- Each feature owns its data validation, schema migrations and backup coverage. Migrations share one numbered sequence, so a new one takes the next unused number. The companion copies an existing database before upgrading it and stops if the copy fails. When adding or changing persistent data, update the shared backup and restore logic and its tests in the same change.
- Modules and the companion update separately. Give each feature a contract number, declared in both the companion and the module, and raise it in both when the data they exchange changes. Refuse saves when the numbers differ. Reject unknown fields instead of dropping them.
- Checksum backups over the saved data itself. Give each feature's section its own version, raise it when that data changes, and keep reading earlier versions. Test with files written by earlier releases.
- Use one administrator-only backup and restore workflow for all Plus features. Require administration to be enabled with verified administrator write access. Include only the features that are enabled and that this administrator can change, and say which ones those are. Leave every other feature's data unchanged. Validate the entire backup before replacing data. Restore in one transaction so a failure leaves the household's existing data intact. Restore a file from another address only after the administrator confirms that address.

## Integration and access

- For each manifest ID, use `ext:<id>` and `/api/extensions/<id>/`. Route each prefix to the same companion. Check the requested module independently. Disabling administration must leave enabled features usable.
- Resolve the caller on the server through Yuvomi's `GET /api/v1/auth/me` at a configured internal origin. Derive identity and access from the verified response. Never trust a client-supplied actor, role or permission.
- Enforce feature enablement and permissions on every API route. Restrict household configuration to administrators. Deny writes for read-only users. If identity or authorization cannot be established, deny access and report the failure clearly. Reuse Yuvomi's successful answers for the same session for no more than a few seconds, because all requests share its rate limit.
- Protect cookie-authenticated writes against cross-site requests. Forward credentials only to the configured Yuvomi origin. Keep local network access subject to the same checks.
- A disabled feature must stop serving its data and running jobs while retaining its records. Keep personal display preferences separate from household enablement.

## Data and scheduling

- Make migrations repeatable on startup and test upgrades against populated fixtures. Document backup and recovery before shipping schema changes.
- Seed editable examples once. Respect deletions, including an intentionally empty plan. Use stable identifiers so renames and moves preserve history.
- Record completions against a task, an occurrence and a verified actor. Handle retries and concurrent updates without duplicating history or overwriting another member's work. Keep history when a new occurrence starts.
- Calculate calendar boundaries in the household time zone. Use an injectable clock and a single calculation for previews, the active zone and task eligibility. Define ambiguous schedule rules before encoding them.
- Keep scheduled work safe to repeat after a restart. Never report an unsaved change as synchronized.

## Interface

Use Yuvomi's documented theme, layout and navigation conventions. Scope styles to the extension. Support narrow screens, keyboard operation, accessible labels and light and dark themes. Render household text safely. Clean up timers, requests and event listeners when the user leaves the page.

## Verification and handoff

Use the checks relevant to the change. Discover commands from the repository's actual tooling. Run formatting, vet and race tests for Go changes. Verify module packaging and browser behavior for UI changes. Verify links and paths for documentation edits.

| Change | Cases to cover |
| --- | --- |
| Scheduling | Shared rooms, overlapping zones, weekday restrictions, Monday boundaries, leap days, daylight saving changes, per-task intervals and routine period boundaries |
| Access | Signed out, read-only, member, administrator, independent module switches, wrong API prefix and unavailable Yuvomi |
| Persistence | Fresh setup, restart, upgrade, retry, simultaneous edits from two clients and preserved completion history |
| Backup and restore | Round-trip all features together and each one alone, preserve empty data and history, reject incompatible backups and verify rollback after a partial failure |
| Interface | Mobile and desktop layouts, keyboard access, empty plan, failed save, reconnect and navigation away |
| Deployment | Same-origin proxy path, direct-port behavior and persistence after container replacement |

Summarize the files changed, checks run, remaining risks and decisions awaiting review. Distinguish simulated checks from verification in a running Yuvomi instance. Keep release, publication and deployment separate from routine development.
