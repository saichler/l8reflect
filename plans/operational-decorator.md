# Plan: the `operational` decorator

**Status: draft, waiting for approval. Nothing is changed yet. Git commands and vendoring only when you say.**

## 1. Goal
A model marks a field `operational` in its .proto file. Operational data is part of the relational model, but it
changes so often that persisting it has no value: after a crash the next poll or update brings it back, the stored
value is stale the moment it is written, or it is the latest value of something that changes over time. The ORM never
persists it; it lives in the cache and the replicas only.

## 2. Decisions (2026-12-04)
1. The ORM leaves operational fields out of inserts and updates.
2. A PATCH that changes only operational fields does no database write.
3. Operational values live only in the cache and the replicas.
4. Change notifications still go out for them, as for any other field.
5. The column (or sub-table) stays in the database, always empty. A record read from the database has the field, with
   no value.
6. A query on an operational field is answered from the cache when the service has one. With no cache it goes to the
   database, where the empty value never matches the criteria, so nothing is returned.
7. What a service holds after a restart is that service's design-time choice, not a framework rule. The probler box
   does not load its data from the ORM; the chat pod does, and its operational fields start empty.
8. This is for the ORM only. Services that persist through their own key-value store (SLA `Store()`) are not
   changed.

## 3. Today
- Decorators are read from the models by `introspecting/modeldecorators.go` (proto-decorators plan, Phase 2) and kept
  on the type's node as lists of Go field names. `decorators.proto` uses 50810-50814; the enum ends at `Aimask = 10`.
- **ORM write path** (l8orm):
  - `OrmService.do` (`persist/OrmDoAction.go:27`): Before callback → `cacheAction` (cache write + notification) →
    `orm.Write` → After callback.
  - `convert.ConvertTo` (`convert/ConvertTo.go:109`) turns the model into rows: scalar attributes become column
    values; struct, slice and map attributes become rows in sub-tables. PATCH already skips zero values.
  - `Statement.RowValues` (`stmt/Statement.go:55`): a missing column value is sent as NULL. INSERT is an upsert over all
    columns; PATCH is `UPDATE ... SET col=COALESCE($n, col)`, so NULL keeps the stored value.
  - `Postgres.Write` (`plugins/postgres/Write.go:107`) opens a transaction and executes one statement per row, even
    when a PATCH row carries nothing but its key.
- **ORM read path:** `OrmService.Get` (`persist/OrmService.go:185`) tries the cache first (`cacheGet`, `cacheFetch`),
  then the database. Rows read from the database are posted into the cache (`cacheElements`, `OrmCache.go:130`).
- Notifications are created by the cache from the updater's changes (`cache.Patch`, `createUpdateNotification`),
  independent of the database write. Nothing there changes.

### Framework bugs found while reading (ReportInfraBugs)
| # | Where | Expected | Actual | Impact | Fixed in |
|---|-------|----------|--------|--------|----------|
| B1 | l8orm `cacheElements` (`OrmCache.go:130`) | A database read adds what the cache is missing | Every row read from the database is `Post`ed into the cache, which replaces an item already there | With operational fields, any query that falls through to the database wipes the live values of the items it returns | Phase 3 |
| B2 | l8orm `Postgres.writeData` (`Write.go:50`) | A PATCH row with no value to change is not sent | An `UPDATE` with every column NULL (COALESCE) is executed per such row | A database write that changes nothing; with operational fields every operational-only PATCH would do it | Phase 3 |

## 4. Duplication audit (PlanRequirements)
| Code | Copies | Behavioral lines | Decision |
|------|--------|------------------|----------|
| "Is this field in its parent's decorator list" | `helping.FieldHasDecorator`, used by `AlwaysFullNode` | 1 | Reused for Operational; no new matcher |
| Reading a bool option into a type-node list (`always_full`, `aimask`) | 2, a third for `operational` | ~3 each | Kept as is; one more `if` in `addModelDecorators` |

## 5. Design

### 5.1 l8types
- `decorators.proto`:
  ```proto
  // Live state: kept in the cache and the replicas, never written to the database.
  bool  operational    = 50815;
  ```
- `reflect.proto`: `Operational = 11` in `L8DecoratorType`.
- `tests.proto`: test models (section 8).

### 5.2 l8reflect
- `addModelDecorators`: collects `operational` fields into an `Operational` list on the type's node, like `aimask`.
- **Model errors, at startup (panic, as for key positions):**
  - an operational field that is also part of the primary, unique or non-unique key: a key can't be empty in the
    database;
  - an operational field of a time-series type: it is never in the relational tables, so the option means nothing.
- `helping.OperationalNode(node) bool`: the node's field is in its parent's `Operational` list
  (`FieldHasDecorator(node.Parent, Operational, node.FieldName)`).
- `helping.CopyOperational(node, from, to)`: copies the operational fields of `from` into `to`, the same type. It walks
  nested structs, and map and list entries matched by map key and by the element's primary key. Used by B1.

### 5.3 l8orm
- **`convertTo` (decision 1):** an attribute with `OperationalNode` is skipped, scalar or sub-table. Its column gets no
  value, so INSERT writes NULL and PATCH keeps the NULL. Its sub-table gets no rows. The table schema
  (`verifyTables`) is unchanged, so the column is still there (decision 5).
- **PATCH rows (decision 2, B2):** in `convertTo`, for PATCH, a row is added only when it sets a column that is not part
  of its type's primary key. `Postgres.Write` returns without a transaction when the data has no rows. A PATCH with
  only operational (or zero) values therefore never reaches the database, and the cache and its notification are done
  before, in `cacheAction`, as today.
- **`cacheElements` (B1):** when the item is already in the cache, `CopyOperational` from the cached item into the row
  read from the database, then `Post` it. The cache keeps its live values; everything else is refreshed from the
  database as today.
- **Queries (decision 6):** no change. The cache answers first; the database's WHERE on a NULL column never matches.
- `ConvertTo.go` stays under 450 lines (288 today).

## 6. Phases, each backward compatible, in this order
Each phase ends with its repo's `go/tests` passing with its own `test.sh`, and `go build ./...`. A model without
`operational` behaves exactly as today in every phase.

- **Phase 1, l8types:** 5.1; run `proto/make-bindings.sh`.
- **Phase 2, l8reflect:** 5.2.
- **Phase 3, l8orm:** 5.3 (B1, B2).
- **Phase 4, mark the models, one project at a time, each when you say.** You choose the fields; I propose a list per
  project first (probler, then l8erp and the libraries), then annotate and run `make-bindings.sh`.
- **Phase 5, l8book (`l8book/ai`):** `prime-object.md` gets a rule "Mark live state `operational`", with decisions 1-8
  and the two model errors. `layer-8-arch.md`: l8orm skips operational fields.
- **Phase 6, final verification on KIND** (section 9).

## 7. Process
- One phase at a time: show the exact diff, wait for your approval, change only that, and report.
- Never edit `vendor/`. Vendor only through each repo's `go/vendor.sh`, only when you say. go.mod/go.sum are pushed only
  in l8collector and l8topology.
- Images and clusters only through the official scripts.

## 8. Tests in `go/tests` of each project
Public API only. Maps posted over HTTP use the JSON names from the `protobuf:` tags.

| Project (phase) | Test file | Checks |
|---|---|---|
| l8types (1) | `decorators_test.go` (changed); `tests.proto`: `TestOperational` (key, a plain field, an operational scalar, an operational nested message, an operational map, a nested message holding an operational field), `TestOperationalKey`, `TestOperationalTs` (new) | The bindings carry the option; `Operational = 11` |
| l8reflect (2) | `operational_test.go` (new) | The list on the type node, also on copies inside another type. `TestOperationalKey` and `TestOperationalTs` panic. `OperationalNode` for a scalar, a nested message and a map. `CopyOperational` on nested structs, maps and lists |
| l8orm (3) | `operational_test.go` (new) | POST, then read from the database: operational fields are empty, the others are there. PATCH of only operational fields: no row changed, the cache holds the new value. PATCH mixing both: only the plain field reaches the database. A query on an operational field: answered from the cache; with the cache off, nothing. A query falling through to the database keeps the cached operational values (B1). Existing tests unchanged |
| Each project in 4 | `model_decorators_test.go` (changed) | The marked fields carry the decorator |

## 9. Phase 6: final verification on KIND (PostImplementationE2ETesting, LocalRunViaKind)
- Official images and scripts: build, `kind-stop.sh`, `kind-start.sh`, every pod Running, `cd e2e && npm test`
  (desktop and mobile).
- For each marked model: the live values show and update in the UI; a database read (through the API) shows them empty;
  a pod restart behaves as that service was designed (decision 7).
- No fixed sleeps; cleanup in `afterEach`; no `zzz-` specs left.

## 10. Traceability
| # | Section | Gap / Action Item | Platform | Phase |
|---|---------|-------------------|----------|-------|
| 1 | l8types | `operational` option, enum value, test models | Backend | 1 |
| 2 | l8reflect | Read the option; key and time-series model errors | Backend | 2 |
| 3 | l8reflect | `OperationalNode`, `CopyOperational` | Backend | 2 |
| 4 | l8orm `convertTo` | Skip operational attributes (decisions 1, 5) | Backend | 3 |
| 5 | l8orm PATCH | No database write for operational-only changes (decision 2, B2) | Backend | 3 |
| 6 | l8orm `cacheElements` | Keep cached operational values (B1) | Backend | 3 |
| 7 | Models | Mark the fields, per project | Backend | 4 |
| 8 | l8book | New rule, arch | Docs | 5 |
| 9 | KIND | Section 9 | Backend, Desktop, Mobile | 6 |

## 11. Rule check (l8book/ai)
| Rule | Status |
|------|--------|
| PlanRequirements | Plan in `./plans/`, waiting for approval; duplication audit, platform column, traceability, final verification |
| FrameworkInterfaceBoundaries | No change to `l8types/go/ifs/`. The option and enum value are a model change, flagged here |
| FailFastNoSilentFallback | Operational keys and time-series fields fail at startup |
| ReportInfraBugs | B1, B2 |
| TestLocationAndApproach | All tests in `go/tests/`, public API |
| ProtobufRules | Only `make-bindings.sh` |
| NoGoGenerics, Go 1.16, Maintainability | No type parameters; files under 450 lines |
| VendorAndGit | No vendor edits; vendor via `vendor.sh`; git only when you say |
| PostImplementationE2ETesting | Phase 6 on KIND, desktop and mobile |
| Not applicable | UI rules (no UI change), security config, mock data |

## 12. Not in this plan, and open questions
- **Key-value stores (SLA `Store()`):** out of scope (decision 8); they keep storing the whole item.
- **The UI:** operational fields show and edit as today. Marking them read-only in forms is not in this plan.
- **Which fields are operational:** chosen per project in Phase 4, with your approval.
