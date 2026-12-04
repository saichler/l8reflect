# Plan: decorators declared in the .proto models

**Status: draft, waiting for approval. Nothing is changed yet. Git commands and vendoring only when you say.**

## 1. Goal
A model's decorators (primary key, unique key, non-unique key, always full, aimask) are declared once, as options in its
.proto file. The introspector reads them when it builds the type's node. A service no longer passes its primary key in
the SLA, and the UI node no longer registers it.

## 2. Decisions (2026-12-04)
1. Keys are an option on each field, with the field's position in the key (`[(l8reflect.primary_key) = 1]`).
2. When the model and the code (SLA, `RegisterType`) declare different keys, the service fails at startup.
3. AIMask moves to l8types now, as a decorator named `aimask`. `mask` is reserved for passwords and API keys later.
4. The unused decorator types `Title`, `Editor`, `Ignore` and `IgnoreAttr` are removed, to be added again later.
5. The UI's JS `primaryKeys` stay as they are for now (section 12).
6. The masker fails instead of falling back: a tool result about a model it can't resolve, or that isn't JSON, is not
   sent to the LLM (Phase 4).

## 3. Today
- `L8DecoratorType` (l8types `proto/reflect.proto:72`) has 9 types. Only Primary, Unique, NonUnique and AlwaysFull are
  set anywhere. NoNestedInspection has a setter with no callers.
- Decorators are added by code after the node is built (`decorators.go:38-102`). For one type the primary key is in the
  service's SLA (`NewOrmSLA(..., "EmployeeId", ...)`), on the UI node (`common.RegisterType(..., "EmployeeId")`) and in
  the UI JS.
- AIMask (`l8ai/proto/aimask.proto`, field option 50800) is read by the l8ai masker straight from the descriptor
  (`masking/masker.go:89`). It is used in probler (1 file), l8erp (32 files, 237 fields), l8secure (1 file) and l8ai
  tests.

### Framework bugs found while reading (ReportInfraBugs)
| # | Where | Expected | Actual | Impact | Fixed in |
|---|-------|----------|--------|--------|----------|
| B1 | l8services `ServiceActivate.go:64-66` | Keys registered only when the SLA has them; errors stop the service | All 3 setters run for every service, also with empty lists, and their errors are ignored | Every service item gets empty Unique and NonUnique decorators; a failed key registration goes unnoticed | Phases 2, 3 |
| B2 | l8reflect `addDecorator` (`decorators.go:270`) | A conflicting key is reported | The last caller replaces the decorator silently | Two places with different keys: the later one wins | Phase 2 |
| B3 | l8reflect `addNode` (`Helpers.go:59`) | Every node of a type carries the type's decorators | A type inside another type gets a copy of the type's node; a decorator added after the copy is missing on it | Key lookups on nested nodes depend on startup order | Phase 2 (decorators are set before any copy) |
| B4 | l8reflect `AddAlwayOverwriteDecorator(path)` | Applies to that field only | For a message-typed field, the node can be the shared type node, so copies carry it to other fields of that type | Possible full overwrite of an unrelated field | Model path avoids it (5.3); the path API is unchanged |

## 4. Duplication audit (PlanRequirements)
| Code | Copies | Behavioral lines | Decision |
|------|--------|------------------|----------|
| Body of `AddPrimaryKeyDecorator`, `AddUniqueKeyDecorator`, `AddNonUniqueKeyDecorator` (`decorators.go:38-75`), which differ only in the decorator type | 3 | ~9 each | **Phase 0:** one helper; behavior unchanged |
| JSON key to field matching in the masker: `fieldOf` and `looseField` (`masker.go:262-329`) | 2 | ~10 each | Phase 4: the node walk uses one matcher |
| SLA keys passed to the introspector in l8services (manager and base), l8orm, l8common and l8parser | 5 | 1-3 each, ~15 in all (below the guideline's 100) | Not extracted. Each is one framework call, and after Phase 5 they pass empty lists, which keep the model's key. Removing them is in section 12 (l8orm must stay backward compatible) |
| Per-project keys in SLAs, `RegisterType` and `models.go` | hundreds | configuration, not behavior | Removed by Phase 5 (the models hold them) |

## 5. Design

### 5.1 l8types: `proto/decorators.proto` (new, package `l8reflect`)
```proto
syntax = "proto3";
package l8reflect;
option go_package = "./types/l8reflect";
import "google/protobuf/descriptor.proto";

// Decorators of a model, read by the introspector when it builds the type's node.
extend google.protobuf.FieldOptions {
  // The field's position in the key, from 1. 0 or unset: not part of the key.
  int32 primary_key    = 50810;
  int32 unique_key     = 50811;
  int32 non_unique_key = 50812;
  // Updates replace the whole value of this field instead of merging it.
  bool  always_full    = 50813;
  // The chat agent never sends this field's value to the LLM in clear text.
  bool  aimask         = 50814;
}
```
- The numbers differ from AIMask's 50800. While l8ai's old option is still linked into a binary, the same number on
  `FieldOptions` would make protobuf panic at startup.
- Projects download it like `api.proto`, and rewrite `"./types/l8reflect"` to
  `"github.com/saichler/l8types/go/types/l8reflect"`, so only l8types registers it.

A model:
```proto
import "decorators.proto";
message Employee {
  string employee_id = 1 [(l8reflect.primary_key) = 1];
  string national_id = 7 [(l8reflect.aimask) = true];
}
```

### 5.2 l8types: `L8DecoratorType`
`Title = 4`, `Editor = 5`, `Ignore = 7` and `IgnoreAttr = 8` are removed, and `Aimask = 10` is added. `Invalid = 0` stays
as the zero value. Nothing outside the generated code uses the removed values.

### 5.3 Where each decorator is kept
Every decorator read from a model is kept on the **type's own node**, as a list of Go field names, the same shape as
the keys today:
- `Primary`, `Unique`, `NonUnique`: the fields in key order.
- `AlwaysFull`, `Aimask`: the fields that have it.

A field's own node is not used, because of B4.

### 5.4 l8reflect: read the options while building the node
New file `introspecting/modeldecorators.go`, called from `inspectStruct` right after `localNode.IsStruct = true`:
```go
// addModelDecorators adds the decorators declared in the .proto file of a
// generated type (decorators.proto) to its node. A type that is not a proto
// message has none.
func addModelDecorators(_type reflect.Type, node *l8reflect.L8Node) {
	msg, ok := reflect.New(_type).Interface().(proto.Message)
	if !ok {
		return
	}
	fields := msg.ProtoReflect().Descriptor().Fields()
	keys := newModelKeys(_type.Name())
	alwaysFull := make([]string, 0)
	aimask := make([]string, 0)
	for i := 0; i < _type.NumField(); i++ {
		goField := _type.Field(i)
		fd := fields.ByName(protoreflect.Name(protoName(goField.Tag.Get("protobuf"))))
		if fd == nil {
			continue
		}
		opts, ok := fd.Options().(*descriptorpb.FieldOptions)
		if !ok || opts == nil {
			continue
		}
		keys.add(l8reflect.L8DecoratorType_Primary, proto.GetExtension(opts, l8reflect.E_PrimaryKey).(int32), goField.Name)
		keys.add(l8reflect.L8DecoratorType_Unique, proto.GetExtension(opts, l8reflect.E_UniqueKey).(int32), goField.Name)
		keys.add(l8reflect.L8DecoratorType_NonUnique, proto.GetExtension(opts, l8reflect.E_NonUniqueKey).(int32), goField.Name)
		if proto.GetExtension(opts, l8reflect.E_AlwaysFull).(bool) {
			alwaysFull = append(alwaysFull, goField.Name)
		}
		if proto.GetExtension(opts, l8reflect.E_Aimask).(bool) {
			aimask = append(aimask, goField.Name)
		}
	}
	keys.addTo(node) // panics on a repeated or missing position: a model error, found at startup
	addFieldsDecorator(l8reflect.L8DecoratorType_AlwaysFull, alwaysFull, node)
	addFieldsDecorator(l8reflect.L8DecoratorType_Aimask, aimask, node)
}
```
- `protoName` takes `name=` from the generated tag (`protobuf:"bytes,1,opt,name=employee_id,..."`). The Go field name
  is what `KeyForValue` uses today.
- No generics, Go 1.16 level.

### 5.5 l8reflect: when code also declares a key (decision 2)
The Phase 0 helper behind the 3 key setters does this:
- **The model declares this key:**
  - no fields given: the model's key stays (fixes B1);
  - the same fields: nothing changes;
  - other fields: an error, `"primary key of Employee is [EmployeeId] in the model, but [Id] in the code"` (fixes B2).
- **The model does not declare it:** as today.

"Declared in the model" is read again from the type's descriptor, so `L8Decorator` needs no new field.
`ifs.IDecorators` is unchanged (FrameworkInterfaceBoundaries).

### 5.6 l8reflect: the AlwaysFull reader
`MapComparator.go:48` also accepts the field when it is in its parent's `AlwaysFull` list:
```go
alwaysFull := decorators.BoolDecoratorValueForNode(node, l8reflect.L8DecoratorType_AlwaysFull) ||
	fieldHasDecorator(node.Parent, l8reflect.L8DecoratorType_AlwaysFull, node.FieldName)
```
The first check keeps `AddAlwayOverwriteDecorator("l8role.rules")` working as today.

## 6. Phases, each backward compatible, in this order
Each phase ends with its repo's `go/tests` (section 8) passing with the repo's own `test.sh`, and `go build ./...`.

- **Phase 0, l8reflect:** one helper for the 3 key setters (section 4). Behavior is unchanged, and the existing tests
  pass.
- **Phase 1, l8types:**
  - add `decorators.proto` and the enum change;
  - add `decorators.proto` to `proto/make-bindings.sh`, then run it; never compile a single file;
  - add the test models to `tests.proto`.
- **Phase 2, l8reflect:** sections 5.4-5.6.
- **Phase 3, services take the key from the model:**
  - **l8services `ServiceActivate.go:64-66`:** panic on an error from the 3 key setters, as lines 69-72 already do for
    AlwaysOverwrite (B1).
  - **l8common:**
    - `NewOrmSLA`: `primaryKey == ""` sets no SLA key. Today `SetPrimaryKeys("")` gives the key `[""]`.
    - `activateService`: panic on an error from `AddPrimaryKeyDecorator`. Also panic when neither the model nor the SLA
      gives a primary key; this replaces `service_factory.go:78`.
    - `RegisterType`: `pkField == ""` adds no key, and an error panics.
  - **l8parser `ParsingService.go:76`:** take the key from the introspector after line 78, not from
    `sla.PrimaryKeys()[0]`.
  - **l8orm:** no change. `OrmService.go:68` already returns the error, and an empty SLA list keeps the model's key.
- **Phase 4, AIMask moves to l8types:**
  - **l8ai masker:** reads the `Aimask` decorator from the introspector's node. One matcher maps JSON keys to Go field
    names (case-insensitive, without underscores), as `pathMasked` does for aggregates today. `masker.go` stays under
    450 lines. The l8ai tests and `testtypes.proto` change to `(l8reflect.aimask)`.
  - **l8ai, no fallback (decision 6):** `MaskJSON` returns an error when a result names a model and the model can't
    be resolved (today it is sent unmasked, `masker.go:144-146`), or when the result isn't JSON (today only the
    free-text patterns are masked, `masker.go:147-153`). `toolLoop` (`turn/run.go:172`) sends the LLM
    `"Error: ..."` with `IsError` instead of the data. A result with no model holds no record values and is sent as
    today: `list_modules`, `export_csv`, `create_file` and the web tools. `describe_model` (`executor.go:84`) returns
    no model, because its result is a schema in plain text.
  - **probler, l8erp, l8secure:** their `.proto` files change from `import "aimask.proto"` and `(l8ai.AIMask)` to
    `import "decorators.proto"` and `(l8reflect.aimask)`. Each `make-bindings.sh` downloads `decorators.proto`, removes
    it afterwards and rewrites `./types/l8reflect`; then it is run.
  - **Last:** delete l8ai `proto/aimask.proto` and `go/types/l8ai/aimask.pb.go`. Before that, projects still download
    it from l8ai main.
- **Phase 5, primary keys move into the models, one sub-phase at a time, each when you say.** For each model, annotate
  the keys and run `make-bindings.sh`. Then pass `""` in `NewOrmSLA` and `RegisterType`, and remove the
  `AddPrimaryKeyDecorator` lines.
  - **5a, l8types framework models:** health, services, web and notification. Used by l8bus `HealthService`, l8services
    and l8utils.
  - **5b, libraries:** l8secure, l8ai, l8alarms, l8events, l8notify, l8topology, l8pollaris, l8logfusion, l8bugs,
    l8rubi, l8opensim, opensim, l8secure-scan.
  - **5c, probler:** its models, and `prob/common/models/models.go` for the UI node.
  - **5d, l8erp:** 248 services and `erp/ui/shared*.go`.
- **Phase 6, l8book (`l8book/ai`):**
  - **`prime-object.md` Rule 8:** `(l8reflect.aimask)` from `decorators.proto` in l8types, with the new generation
    lines.
  - **New Rule 9, "Declare a model's keys in its .proto":** with `primary_key`, `unique_key`, `non_unique_key` and
    `always_full`, and the failure when code disagrees.
  - **`layer-8-guide-lines.md`:**
    - Maintainability "UI Type Registration";
    - SystemServicesRequired: the `RegisterType` lines take `""`;
    - ProtobufRules: a pointer to Rules 8 and 9.
  - **`layer-8-arch.md`:** l8reflect (decorators come from the models) and l8ai (masks `(l8reflect.aimask)` fields).
- **Phase 7, final verification on KIND** (section 9).

## 7. Process
- One phase at a time: show the exact diff, wait for your approval, change only that, and report.
- Never edit `vendor/`. Dependencies are picked up through each repo's own `vendor.sh` or `test.sh`, only when you say.
- Images and clusters only through the official scripts: l8secure `build-images.sh`, `go/build-all-images.sh`,
  `k8s/kind-start.sh` and `k8s/kind-stop.sh`.

## 8. Tests in `go/tests` of each project
All new tests go in `go/tests/`. They use only the public API: `NewIntrospect`, `Inspect`, `Decorators()`, the updater,
services activated on the l8test topology, or HTTP. They don't call unexported functions. Maps posted over HTTP use the
JSON names from the `protobuf:` tags.

| Project (phase) | Test file in `go/tests/` | Checks |
|---|---|---|
| l8types (1) | `decorators_test.go` (new); `tests.proto`: `TestDecorated` and `TestDecoratedSub` (new) | The generated bindings carry every option. The enum has no 4, 5, 7 or 8, and `Aimask = 10` |
| l8reflect (0, 2) | `model_decorators_test.go` (new) | Primary, Unique and NonUnique come from the model, composite keys in position order. The same keys from code are accepted, other keys give the error, and no keys keep the model's. A repeated position panics. AlwaysFull and Aimask are lists on the type's node. Copies inside another type carry them (B3). The updater replaces the whole map of a model AlwaysFull field. Existing tests pass unchanged |
| l8services (3) | `model_keys_test.go` (new) | A service with no SLA key, on `TestDecorated`: POST, GET, PUT, PATCH and DELETE by the model's key across the topology. An SLA with other keys panics at activation; the same keys start. A model and SLA without Unique or NonUnique get no empty decorators (B1) |
| l8orm (3) | `model_keys_test.go` (new) | The ORM service with a model key and no SLA key: write, read and delete by key. Existing tests unchanged |
| l8common (3) | `go/tests/` (new, with a `test.sh` like the other repos) | `NewOrmSLA("")` sets no key. `RegisterType("")` keeps the model's key, and `RegisterType` with another key panics. `activateService` opens a database and is covered on KIND (Phase 7) |
| l8parser (3) | `model_keys_test.go` (new) | A parsing service with the key only in the model keys its items by it |
| l8ai (4, 5b) | `Agent_test.go`, `TestModels.go` (changed); `Masking_test.go` (new) | Masking through the node: scalar, list, map, nested message and aggregate. A result about a model that is not registered, or that isn't JSON, reaches the LLM as an error with no data (llmsim request). `list_modules` and `describe_model` still work |
| l8secure (4, 5b) | `model_decorators_test.go` (new) | Its 2 aimask fields have the decorator. After 5b, each service model's key comes from the model |
| probler (4, 5c) | `model_decorators_test.go` (new) | `Secret` has Aimask on `Data` and `StringData`. After 5c, every type in `models.go` has its key from the model; today's list becomes the expected table |
| l8erp (4, 5d) | `aimask/TestAIMaskAnnotations_test.go` (changed); `keys/TestModelKeys_test.go` (new) | The 237 aimask fields. After 5d, every service model's key from the model equals the key its SLA had before |
| Each library in 5a-5b | `model_keys_test.go` (new) | Each service model's key comes from the model. l8events and l8notify get `go/tests/` and `test.sh` |

## 9. Phase 7: final verification on KIND (PostImplementationE2ETesting, LocalRunViaKind)
- **Official images and scripts, one step at a time:** build the images, `kind-stop.sh`, `kind-start.sh` (it seeds the
  mock data), wait for every pod Running, then `cd e2e && npm test` (desktop and mobile).
- **probler (after 5c):**
  - every section, desktop and mobile: navigate, data loads, row click, view and edit forms, create (POST generates the
    id from the model's key);
  - Tanto, desktop and mobile chat: a question about a Kubernetes Secret, where `data` and `string_data` reach the LLM
    masked (llmsim log) and the user sees the values;
  - startup logs show no key error.
- **l8erp (after 5d):** the same on l8erp's KIND and e2e, every section, including the aimask fields through Tanto.
- **Any new e2e spec:** no fixed sleeps, cleanup in `afterEach`, no `zzz-` specs left.

## 10. Traceability
| # | Section | Gap / Action Item | Platform | Phase |
|---|---------|-------------------|----------|-------|
| 1 | l8reflect `decorators.go` | One helper for the 3 key setters | Backend | 0 |
| 2 | l8types | `decorators.proto`, enum change, `make-bindings.sh`, test models | Backend | 1 |
| 3 | l8reflect | Read options in `inspectStruct` (B3) | Backend | 2 |
| 4 | l8reflect | Model vs code: keep, accept or error (B1, B2) | Backend | 2 |
| 5 | l8reflect `MapComparator` | AlwaysFull from the parent's list (B4) | Backend | 2 |
| 6 | l8services | Panic on key setter errors (B1) | Backend | 3 |
| 7 | l8common | `NewOrmSLA("")`, `activateService`, `RegisterType("")` | Backend | 3 |
| 8 | l8parser | Key from the introspector | Backend | 3 |
| 9 | l8ai masker | Aimask from the node; one matcher; no fallback (decision 6) | Backend (chat agent) | 4 |
| 10 | probler, l8erp, l8secure protos | `(l8reflect.aimask)`, `make-bindings.sh` | Backend | 4 |
| 11 | l8ai | Delete `aimask.proto` and `aimask.pb.go` | Backend | 4 |
| 12 | l8types framework models | Keys in the models | Backend | 5a |
| 13 | Libraries | Keys in the models | Backend | 5b |
| 14 | probler | Keys in the models; UI node `models.go` | Backend, Desktop, Mobile | 5c |
| 15 | l8erp | Keys in the models; UI node `shared*.go` | Backend, Desktop, Mobile | 5d |
| 16 | Each project | `go/tests` (section 8) | Backend | with its phase |
| 17 | l8book | Rule 8, new Rule 9, guide lines, arch | Docs | 6 |
| 18 | probler on KIND | Every section and Tanto masking | Backend, Desktop, Mobile | 7 |
| 19 | l8erp on KIND | Every section and Tanto masking | Backend, Desktop, Mobile | 7 |
| 20 | UI JS `primaryKeys` | Stay; TypeScript bindings to explore | Desktop, Mobile | Section 12 |

## 11. Rule check (l8book/ai)
| Rule | Status |
|------|--------|
| PlanRequirements | Plan in `./plans/`, waiting for approval. Duplication audit (section 4), platform column (section 10), traceability matrix, final verification (Phase 7) |
| FrameworkInterfaceBoundaries | No change to `l8types/go/ifs/`. The enum and the options are a model change in `l8types/proto`, flagged here to the owner |
| FailFastNoSilentFallback | Key conflicts and bad positions fail at startup. The masker's two fallbacks are removed (decision 6) |
| ReportInfraBugs | B1-B4 reported with what fails, where, expected vs actual, and impact |
| TestLocationAndApproach | All tests in `go/tests/`, through the public API, with no `_test.go` next to the source |
| TestDataFieldVerification | Maps posted in tests use the JSON names from the `protobuf:` tags |
| ProtobufRules / Prime Rule 7 | Only `make-bindings.sh` (with `-i`); then check that the `.pb.go` files exist and `go build ./...` passes |
| Enum Zero Value | `Invalid = 0` stays |
| Prime Rule 3 (string UUID key) | Unchanged. The option doesn't check the type; framework composite keys (e.g. `L8File` Path+Name) are not Prime Objects |
| Prime Rule 8 (AIMask) | Rewritten in Phase 6 |
| PrimeObjectReferences Rule 2 | Unchanged. Copies now carry decorators (B3), but direct references are still forbidden |
| Maintainability | Files under 450 lines. `GenerateID` in callbacks unchanged. "UI Type Registration" updated in Phase 6 |
| NoGoGenerics, Go 1.16 | No type parameters, no Go 1.17+ features |
| VendorAndGit | No vendor edits; no `go mod` commands outside the repos' own scripts; git only when you say; `vendor/` untracked |
| CleanupTestBinaries | Only `go build ./...` |
| IntrospectorNodesParams | New code never calls `Nodes(true, true)` |
| PostImplementationE2ETesting, LocalRunViaKind, K8sRules | Phase 7 on KIND, desktop and mobile, no fixed sleeps; no manifest changes |
| SystemServicesRequired | The `RegisterType` lines in the guide change in Phase 6 |
| Not applicable | UI rules (no UI code changes), security config, mock data rules |

## 12. Not in this plan, and open questions
- **UI JS `primaryKeys`:** they stay as they are for now. To explore: TypeScript protobuf bindings generated from the
  same .proto files, including the decorator options, as an optional way for the UI to read the keys from the model too.
- **`NoNestedInspection`:** no callers today. It is kept and gets no option.
- **Removing the 5 SLA key calls (section 4), and the `primaryKey` parameter of `NewOrmSLA` and `RegisterType`:** a
  later cleanup. It breaks every caller, and l8orm must stay backward compatible.
- **l8agent:** legacy, being retired. It keeps its SLA keys, which keeps working.
- **The missing decorators** you mentioned, and `mask` for passwords and API keys.
