# Schema snapshots

One `<table>.json` file per table of schema `onm`: columns (type, nullability, default), constraints (primary key, unique, CHECK, foreign key, exclusion), indexes and, for partitioned parents, the partition key. `internal/platform/db/schematest` compares the live catalogue with the union of these files (SPEC-001 §7 AC-1) and fails on any difference, including a table without a snapshot. Partitions are not listed. Column order is not compared.

**Ownership:** the card that creates a table owns its snapshot file (M1_PLAN §2.1).

## Writing a snapshot

After adding the migration, with Docker available or `ONM_TEST_DATABASE_URL` set:

```sh
make db-schema-snapshot TABLE=<table>
```

Review the file against SPEC-001 §4 before committing it: the tool records what the migration did, not what the spec asked for.

## Adding to another card's table

A later migration sometimes adds an object to an earlier table (for example the foreign key `setting.updated_by → app_user` in `0003`). Do not edit the other card's file. Record the addition in the `amends` section of a snapshot you own:

```sh
make db-schema-snapshot TABLE=setting AMEND=app_user
```

This writes into `app_user.json` whatever the live `setting` table has that the other files do not describe:

```json
{
  "table": "app_user",
  "columns": [],
  "amends": [
    { "table": "setting", "constraints": [ { "name": "…", "type": "foreign_key", "definition": "…" } ] }
  ]
}
```

Only additions can be recorded this way. Changing or dropping an object of another card's table means editing its file, which the Planner has to assign.
