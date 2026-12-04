# Handoff: decorators in the .proto models

For the next session, on another machine. Written 2026-12-04.

## Status
- The plan is `plans/proto-decorators.md`, in this folder. The user answered decisions 1-6.
- No code has changed yet. Start with Phase 0: show its exact diff and wait for an explicit approval (plan section 7).
- When this was written, every repo below was pushed (`main...origin/main`), so a fresh clone has everything.
- Read first: the plan, then `../l8book/ai/layer-8-guide-lines.md`, `../l8book/ai/prime-object.md` and
  `../l8book/ai/layer-8-arch.md`.

## The ask, in the user's words
> Today, when initialing a service you have to pass Primary Key inside the SLA. I want to change that. I want the
> Primary Key to be an annotation inside the model. When the introspector reads the model and builds the node, i want
> it to read the annotation and add them to the node as decorators. in a nutshell, i want to maintain the decorators
> inside the .proto file, in a single place. [...] I know that the AIMASK is actually a decorator for the node. There
> are some decorators missing today that we also need to add, but will attend those later.

Then: "because most, if not all, of this plan is framework work. Make sure the plan has a testing section that adds to
the unit tests at go/tests on each project. Please make sure the plan comply to the ../l8book/ai guide lines."

## Decisions (plan section 2)
1. Keys are a field option with the field's position in the key.
2. A different key in the model and in the code fails at startup.
3. AIMask moves now, named `aimask`: "'mask' is reserved later on for passwords and api keys".
4. Title, Editor, Ignore and IgnoreAttr are removed: "we will re-add them in the future".
5. The UI JS `primaryKeys` stay for now. The user asked for a note to explore TypeScript protobuf bindings as an
   optional solution; it is in plan section 12.
6. "fail instead of a fallback" for the masker (plan Phase 4).

## How the user wants the work done
- **Nothing changes without an explicit approval.** A design idea, an answered question, or "commit the plan" doesn't
  approve the code. Show the exact code and wait. The user's words: "don't change anything until you explain and show
  me you understand the ask".
- **Git:** the user asked to commit and push this plan and handoff. Nobody approved git commands or vendoring for the
  implementation, so ask before running them.
- **l8orm** changes must stay backward compatible. l8ai may break its API.
- **No workarounds.** Report framework bugs: where, expected vs actual, and impact.
- **Dependencies:** never edit `vendor/`. Run `go mod` and vendoring only through each repo's own scripts, and only
  when the user says so.
- **Code:** Go 1.16 level (no generics, no `min`/`max` builtins). Repos ship no `go.mod`, and files stay under 450
  lines.
- **Tests:** unit tests go in `go/tests/`, use only the public API, and run with the repo's `test.sh`. End-to-end runs
  only on KIND. Build images with l8secure `build-images.sh` and `go/build-all-images.sh`, and start the cluster with
  `k8s/kind-stop.sh` and `k8s/kind-start.sh`. Run one step per command, with no shortcuts.
- **Data:** never connect to a database directly; use the API.
- **Bindings:** `.pb.go` files come only from `make-bindings.sh`.
- **Commits:** never commit `probler/go/prob/prctl/probler.crtKey`. End messages with
  `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- **Replies:** short and direct, with no unneeded questions.

## Found while planning
- **Extension numbers:** the new options use 50810-50814. AIMask's 50800 can't be reused: two extensions with the
  same number on `FieldOptions` make protobuf panic at startup while l8ai's `aimask.pb.go` is still linked.
- **Call sites today:**

  | Call | Sites |
  |------|-------|
  | `AddPrimaryKeyDecorator` | 91 |
  | `SetPrimaryKeys` | 33 |
  | `AddUniqueKeyDecorator` | 3 |
  | `AddNonUniqueKeyDecorator` | 2 |
  | `AddAlwayOverwriteDecorator` | 2 (l8secure `RoleService.go:44` and l8services) |
  | `AddNoNestedInspection` | 0 |
- **Which l8ai tool results name a model** (`executor/executor.go:70-99`):
  - query, create, update and delete return their model;
  - `describe_model` returns its model too, but its result is a plain text schema, so Phase 4 changes it to return
    none;
  - `list_modules`, `export_csv`, `create_file` and the web tools return none.
- **Vendoring l8ai, only when told:** the module path is `github.com/saichler/l8ai@<sha>`, not `.../l8ai/go`.
- **Out of scope:** l8agent is legacy, so it stays out.

## Not part of this plan
- **Local changes left uncommitted on the first machine, not on the new one:**
  - l8secure: `postgres/Dockerfile` (PostgreSQL 18 pin) and `go/secure/plugin/probler/probler.json` (llmsim URL);
  - l8opensim: `go/llmsim/LLMSIM-USAGE.md`;
  - l8erp: the `l8ui` submodule pointer;
  - probler: `e2e/README.md`.
- **Deferred by the user:**
  - the l8bus `TestUniCastService` flake;
  - the chat-orm "what is being persisted" fix, which the user is working on (probler `plans/chat-message-replicas.md`;
    Change A was reverted in l8ai `b09d3ee`).
