# Yuvomi Plus

Yuvomi Plus is a planned collection of optional household tools for [Yuvomi](https://github.com/ulsklyc/yuvomi). The first tool is **Zone Cleaning**. A household should be able to turn on the tools it uses and run them all with at most one additional container.

**Status — Design review.** This repository contains the project brief and development guidance. There is no installable release yet. The earlier interactive preview uses temporary sample data.

## Zone Cleaning

Pick a few rooms to focus on, work through their checklists in short sessions, and see what the household has already done. When the rotation returns to a room, the checklist should show what needs attention again.

For example, a kitchen checklist might include wiping cabinet fronts every visit and cleaning the range hood every third visit. Anyone could wipe the cabinets, while one person takes responsibility for the hood. Finishing either task should update the household view and preserve who completed it and when.

### Planned features

| Area | Intended behavior |
| --- | --- |
| Setup | Start with editable examples. Add, rename, reorder or remove zones, rooms and tasks. |
| Rotation | Choose manual, daily, weekly, five-zone FlyLady monthly or custom scheduling. Preview upcoming dates and adjust the current zone. |
| Recurrence | Reset tasks on each visit or give individual tasks their own frequency. Retain completion history across resets. |
| Household | Mix shared tasks with individual assignments and see progress across devices. |
| Focus | Show the current zone on the dashboard. Offer a countdown timer and One Thing mode for a single unfinished task. |

Cleaning lists stay within Zone Cleaning. They should work without creating entries in Yuvomi Tasks, Calendar or Notes.

## How Plus fits into Yuvomi

- Keep the standard Yuvomi installation and use its supported extension interfaces, accounts and permissions.
- Let administrators enable tools independently. Turning a tool off should preserve its data.
- Share infrastructure across tools. Adding a second tool should require no new container, database server or login.
- Keep household data local and support private networks without public DNS or inbound internet access.

### Proposed deployment

The initial target is **Yuvomi v2.104.0 on Unraid with Docker and Nginx Proxy Manager**. This is a compatibility target pending testing.

The proposed companion service runs one Go process with a persistent SQLite database. Yuvomi serves the interface. The existing HTTPS proxy forwards each registered extension API path to the same companion service. The service checks the caller's Yuvomi session and permissions before accessing Plus data.

Direct access to Yuvomi's own port bypasses those proxy rules. Shared features would need equivalent routing there. The interface should explain how to reach the working address if the service is unavailable.

### Decisions still open

1. Should Plus use a single Yuvomi module with feature switches or separate module entries backed by the same service? Compare permissions, navigation and installation effort.
2. How should the cleaning screen present today's focus, assignments and upcoming rotations?
3. How should partial weeks, skipped days and schedule edits affect the next reset?

## Installation and development

Build, installation, upgrade and recovery instructions will accompany the first tested implementation. Until then, no server configuration changes are needed.

- [Repository guidance for coding agents](AGENTS.md)
- [Yuvomi v2.104.0 extension guide](https://github.com/ulsklyc/yuvomi/blob/v2.104.0/MODULES.md)
- [Home Routines Focus Zones](https://www.homeroutines.com/help/zones/) — workflow reference
