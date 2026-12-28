<p align="center">
  <img src="header.png" alt="Flow — YAML-driven headless workflow engine, made by Crumble and xlsft" width="100%" />
</p>

<h1 align="center">Flow</h1>

<p align="center">
  Define workflows in YAML. Work with them through GraphQL, embedded Go or the CLI.
</p>

> [!NOTE]
> Flow is in the design stage. This repository contains the specification and brand assets.
> The engine and client packages are not yet available.

## One record, multiple workflows

A contract can be in negotiation on the sales board and under review on the legal
board. Both teams work on the same record. Each team has its own stage, order,
local fields and discussion. A portal can hold the sales process until legal
finishes its review.

Flow is designed for a single tenant per instance, with PostgreSQL for persistence.
The application supplies the interface and handles domain events.

## Explore the design

- [Architecture](docs/design.md) covers shared records, placements and transactions.
- [Workflows](docs/workflow.md) describes stages, transitions, conditions and portals.
- [Access](docs/access.md) explains identities, roles and permissions.
- [Discussion](docs/discussion.md) and [attachments](docs/attachments.md) cover threads and files.
- [Clients](docs/clients.md) outlines the TypeScript SDK and Nuxt module.

[All documentation](docs/README.md) · [Brand assets](docs/brand.md)
