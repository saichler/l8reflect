# Handoff: the decorators session of 2026-12-04

For the next session. It covers what changed on 2026-12-04: phases 0-4 of `plans/proto-decorators.md` and phases 1-3
of `plans/operational-decorator.md`. When this was written every repo below was pushed (`main...origin/main`).
Read `plans/proto-decorators-handoff.md` first for how the user wants the work done; it still applies.

## 1. Proto decorators (`plans/proto-decorators.md`), phases 0-4: done
A model declares its keys, `always_full` and `aimask` as field options (l8types `proto/decorators.proto`). The
introspector reads them when it builds the type's node, and a service no longer needs its primary key in the SLA.

| Repo | Commit | Change |
|------|--------|--------|
| l8reflect | `9222ceb` | Phase 0: one helper behind the 3 key setters. All 3 now fall back to `Inspect` and return their errors |
| l8types | `923dba4` | Phase 1: `decorators.proto` (options 50810-50814); the enum drops 4, 5, 7, 8 and adds `Aimask = 10`; test models `TestDecorated*` |
| l8reflect | `4efa324` | Phase 2: `introspecting/modeldecorators.go` reads the options in `inspectStruct`; model vs code key check (same keys accepted, other keys an error, none keep the model's); `helping/decorators.go` (`AlwaysFullNode`, `FieldHasDecorator`) used by `MapComparator` |
| l8services | `666830f` | Phase 3: `addKeyDecorators` panics on a key error; Unique/NonUnique only when the SLA has them (B1) |
| l8common | `7e0d087` | Phase 3: `NewOrmSLA("")` sets no key; `registerPrimaryKey` panics on a conflict or no key; `RegisterType("")` keeps the model's key; new `go/tests` and `test.sh` |
| l8parser | `9f0c373` | Phase 3: the key comes from the introspector |
| l8orm | `4bf9092` | Phase 3: `TestOrmModelKeys` (test only; never run, see section 4) |
| l8ai | `5170761`, `0c062f6` | Phase 4: the masker reads the `Aimask` decorator from the node; `MaskJSON` returns an error for an unregistered model or non-JSON (no fallback); `describe_model` returns no model; `aimask.proto` and `aimask.pb.go` deleted |
| probler | `032d50e` | Phase 4: Secret's 2 fields use `(l8reflect.aimask)` |
| l8erp | `2070c11c` | Phase 4: 237 fields use `(l8reflect.aimask)` |
| l8secure | `4117f57` | Phase 4: L8ApiKey's 2 fields use `(l8reflect.aimask)` |

**Verified on KIND (probler), after rebuilding all probler images:** chat e2e, desktop and mobile, 37 passed; stack
suite 12 passed. Secret masking through Tanto is not exercised by those specs; that is Phase 7.

**Still to do (each only when the user says):** Phase 5 (keys into the models: 5a l8types framework models, 5b
libraries, 5c probler, 5d l8erp), Phase 6 (l8book: `prime-object.md` Rule 8 still describes `aimask.proto`; new Rule 9),
Phase 7 (full KIND verification, including Secret masking through Tanto).

## 2. Operational decorator (`plans/operational-decorator.md`), phases 1-3: done
Operational data is a field of the relational model whose value changes so often that persisting it has no value. The
ORM never writes it; it lives in the cache and the replicas, and notifications still go out. The user's decisions are
plan section 2. Two of them are easy to get wrong:
- **ORM only.** Services that persist through their own key-value store (SLA `Store()`) are not changed.
- **A restart is not a "gap".** What a service holds after a restart is its own design-time choice (the probler box
  doesn't load from the ORM; the chat pod does).

| Repo | Commit | Change |
|------|--------|--------|
| l8types | `e761e37` | Phase 1: option `operational = 50815`, `Operational = 11`; test models `TestOperational`, `TestOperationalSub`, `TestOperationalKey`, `TestOperationalTs` |
| l8reflect | `9d8997b` | Phase 2: the option becomes an `Operational` list on the type node; startup panic on an operational key field or time series; `helping/operational.go`: `OperationalNode`, `OperationalField`, `CopyOperational`. Includes the plan |
| l8orm | `9e28142` | Phase 3: `convertTo` skips operational attributes; a PATCH row that sets only its key is dropped and `Postgres.Write` opens no transaction without rows (B2); `cacheElements` copies the cached operational values into rows read from the database (B1) |

**Tests:** l8types and the full l8reflect suite pass. In l8orm, `TestOperationalNotConverted` and
`TestOperationalPatchRows` pass; `TestOperationalOrmService` (write, query, cache, B1) has not run (section 4).

**Still to do (each only when the user says):** Phase 4 (mark model fields, per project, the user picks them),
Phase 5 (l8book), Phase 6 (KIND).

## 3. Vendoring and go.mod (the user's rules, learned the hard way)
- Vendor a repo only with its `go/vendor.sh`. If it has none, add one (template: `../l8erp/go/vendor.sh`), commit and
  push it, then run it. Never vendor through `test.sh`.
- **go.mod and go.sum are pushed only in l8collector and l8topology.** A committed `go/go.mod` in a library makes `go/`
  a separate module and breaks every importer's image build. It happened on 2026-12-04: vendor.sh copies committed
  go.mod in l8orm, l8parser and probler, and all probler images broke. Fixed by untracking them (`ee9dd51`, `5929233`,
  `d892866`) and removing the git lines from those vendor.sh copies (added in `39e7a31`, `1d482ba`, `51fbe58`).
- Before running any vendor.sh, check its last lines: the l8collector and l8erp copies end with `git add go.mod go.sum;
  git commit; git push`. l8erp still tracks its go.mod; the user hasn't said whether to change that.
- **Approval for git is per plan.** Approval to commit and push for one plan did not carry over to the next; ask.
- Probler image Dockerfiles run `go mod tidy` against GitHub, so dependencies must be pushed before images are built.

## 4. Environment
- **`/var/loader.so`** (the security plugin the l8test topology tests load) was rebuilt by the user on 2026-12-04.
  Installing it needs sudo, which Claude doesn't have. It has no `admin` credential, so every l8orm Postgres test fails
  at login (`pq: wrong value for "port"`), including `TestPostgresPatch`, `TestOrmModelKeys` and
  `TestOperationalOrmService`. Needs a plugin built with the `default` config. A September copy may still be at
  `/tmp/claude-1000/s/834707414064/scratchpad/loader.so.sep26.bak` (the scratchpad may be gone).
- **Test Postgres:** started with l8orm `scripts/start-postgres.sh` (container `61ee0f7867b1`, `postgres:latest`,
  host network, password `admin`). It may still be running.
- **Testing unpushed cross-repo changes:** a Go workspace outside the repos, e.g. `/tmp/claude-1000/opwork/go.work`,
  with `use` lines for the local `l8types/go`, `l8reflect/go` and `l8orm/go`, then
  `GOWORK=<that file> GOFLAGS=-mod=readonly go test ./tests/`. It touches no repo files and no `vendor/`.
- **License header:** copying it with `head -13` cuts it before `*/`; take 14 lines (the `*/` is line 14).

## 5. Failures that are not ours (seen on 2026-12-04, also without these changes)
- l8services: `TestMapReduce`, `TestReplication`, `TestBaseService`.
- probler: `TestHealth` (health.json missing).
- l8parser: `ClusterTest_test.go` doesn't compile (`common2.K8s_Links_ID`).
- l8erp: `erp/chat-orm` doesn't build (l8ai `ActivateOrm` signature).
- l8ai `go/tests` hang without a chat Postgres; its integration tests live in probler (e2e chat specs).

## 6. Left as is
- l8alarms: the user's uncommitted `k8s/l8alarms-kind.yaml`.
- The l8ai scale issue was raised at the end of the session. The only write-up found is
  `l8ai/plans/l8ai-agent-scaling-assessment.md` (a design assessment, not a bug); the user hadn't yet said what the
  issue is.
