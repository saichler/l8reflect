// © 2025 Sharon Aicler (saichler@gmail.com)
//
// Layer 8 Ecosystem is licensed under the Apache License, Version 2.0.
// You may obtain a copy of the License at:
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.


package tests

import (
	"strings"
	"testing"

	"github.com/saichler/l8reflect/go/reflect/introspecting"
	"github.com/saichler/l8reflect/go/reflect/updating"
	"github.com/saichler/l8types/go/ifs"
	"github.com/saichler/l8types/go/testtypes"
	"github.com/saichler/l8types/go/types/l8reflect"
	"github.com/saichler/l8utils/go/utils/registry"
	"github.com/saichler/l8utils/go/utils/resources"
)

func newDecoratedIntrospector() *introspecting.Introspector {
	return introspecting.NewIntrospect(registry.NewRegistry())
}

func expectFields(t *testing.T, in *introspecting.Introspector, node *l8reflect.L8Node,
	decoratorType l8reflect.L8DecoratorType, expected ...string) {
	t.Helper()
	fields, err := in.Fields(node, decoratorType)
	if err != nil {
		t.Fatalf("%s %s: %s", node.TypeName, decoratorType, err.Error())
	}
	if strings.Join(fields, ",") != strings.Join(expected, ",") {
		t.Fatalf("%s %s: expected %v, got %v", node.TypeName, decoratorType, expected, fields)
	}
}

func expectPanic(t *testing.T, contains string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected a panic")
		}
		if !strings.Contains(r.(string), contains) {
			t.Fatalf("expected a panic with %q, got %v", contains, r)
		}
	}()
	f()
}

func TestModelDecoratorsOnNode(t *testing.T) {
	in := newDecoratedIntrospector()
	node, err := in.Inspect(&testtypes.TestDecorated{})
	if err != nil {
		t.Fatal(err)
	}
	// The key order is the position, not the field order.
	expectFields(t, in, node, l8reflect.L8DecoratorType_Primary, "DecoratedId", "Region")
	expectFields(t, in, node, l8reflect.L8DecoratorType_Unique, "Name")
	expectFields(t, in, node, l8reflect.L8DecoratorType_NonUnique, "Category")
	expectFields(t, in, node, l8reflect.L8DecoratorType_AlwaysFull, "Labels")
	expectFields(t, in, node, l8reflect.L8DecoratorType_Aimask, "Secret", "Sub")

	key, _, err := in.Decorators().PrimaryKeyDecoratorValue(&testtypes.TestDecorated{DecoratedId: "id1", Region: "west"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(key, "id1") || strings.Index(key, "id1") > strings.Index(key, "west") {
		t.Fatalf("expected the key to start with id1 then west, got %s", key)
	}

	// The nested type gets its own model decorators.
	sub, ok := in.NodeByTypeName("TestDecoratedSub")
	if !ok {
		t.Fatal("no node for TestDecoratedSub")
	}
	expectFields(t, in, sub, l8reflect.L8DecoratorType_Primary, "SubId")
	expectFields(t, in, sub, l8reflect.L8DecoratorType_AlwaysFull, "Tags")

	// A model without decorators has none.
	plain, err := in.Inspect(&testtypes.TestProto{})
	if err != nil {
		t.Fatal(err)
	}
	if len(plain.Decorators) != 0 {
		t.Fatalf("expected no decorators on TestProto, got %v", plain.Decorators)
	}
}

func TestModelDecoratorsOnCopies(t *testing.T) {
	// The sub type is inspected first, so the fields of TestDecorated that hold
	// it are copies of its node (B3): each copy carries its decorators.
	in := newDecoratedIntrospector()
	if _, err := in.Inspect(&testtypes.TestDecoratedSub{}); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Inspect(&testtypes.TestDecorated{}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"testdecorated.sub", "testdecorated.subs", "testdecorated.submap"} {
		node, ok := in.Node(path)
		if !ok {
			t.Fatalf("no node for %s", path)
		}
		expectFields(t, in, node, l8reflect.L8DecoratorType_Primary, "SubId")
		expectFields(t, in, node, l8reflect.L8DecoratorType_AlwaysFull, "Tags")
	}
}

func TestModelKeysAndCodeKeys(t *testing.T) {
	in := newDecoratedIntrospector()
	m := &testtypes.TestDecorated{}
	// No fields and the same fields keep the model's key.
	if err := in.Decorators().AddPrimaryKeyDecorator(m); err != nil {
		t.Fatal(err)
	}
	if err := in.Decorators().AddPrimaryKeyDecorator(m, "DecoratedId", "Region"); err != nil {
		t.Fatal(err)
	}
	if err := in.Decorators().AddUniqueKeyDecorator(m, "Name"); err != nil {
		t.Fatal(err)
	}
	node, _ := in.NodeByTypeName("TestDecorated")
	expectFields(t, in, node, l8reflect.L8DecoratorType_Primary, "DecoratedId", "Region")

	// Other fields are an error, and the model's key stays.
	err := in.Decorators().AddPrimaryKeyDecorator(m, "Name")
	if err == nil || err.Error() != "primary key of TestDecorated is [DecoratedId Region] in the model, but [Name] in the code" {
		t.Fatalf("expected the model and code conflict, got %v", err)
	}
	err = in.Decorators().AddPrimaryKeyDecorator(m, "Region", "DecoratedId")
	if err == nil {
		t.Fatal("expected an error for the same fields in another order")
	}
	if err = in.Decorators().AddNonUniqueKeyDecorator(m, "Count"); err == nil {
		t.Fatal("expected an error for another non-unique key")
	}
	expectFields(t, in, node, l8reflect.L8DecoratorType_Primary, "DecoratedId", "Region")

	// A model without keys takes the code's keys, as before.
	if err = in.Decorators().AddPrimaryKeyDecorator(&testtypes.TestProto{}, "MyString"); err != nil {
		t.Fatal(err)
	}
	plain, _ := in.NodeByTypeName("TestProto")
	expectFields(t, in, plain, l8reflect.L8DecoratorType_Primary, "MyString")
}

func TestModelKeyPositionErrors(t *testing.T) {
	expectPanic(t, "has position 1 on both First and Second", func() {
		newDecoratedIntrospector().Inspect(&testtypes.TestDecoratedRepeatedPosition{})
	})
	expectPanic(t, "has position 3 on Third, but only 2 fields", func() {
		newDecoratedIntrospector().Inspect(&testtypes.TestDecoratedMissingPosition{})
	})
}

func decoratedResources() ifs.IResources {
	res := resources.NewResources(log)
	res.Set(registry.NewRegistry())
	res.Set(introspecting.NewIntrospect(res.Registry()))
	return res
}

func TestModelAlwaysFullUpdate(t *testing.T) {
	res := decoratedResources()
	if _, err := res.Introspector().Inspect(&testtypes.TestDecorated{}); err != nil {
		t.Fatal(err)
	}
	o := &testtypes.TestDecorated{DecoratedId: "id1", Region: "west",
		Labels: map[string]string{"a": "1", "b": "2"},
		SubMap: map[string]*testtypes.TestDecoratedSub{"x": {SubId: "x", Value: "vx"}}}
	n := &testtypes.TestDecorated{DecoratedId: "id1", Region: "west",
		Labels: map[string]string{"c": "3"},
		SubMap: map[string]*testtypes.TestDecoratedSub{"y": {SubId: "y", Value: "vy"}}}
	// A patch: an always_full field is replaced, other maps are merged.
	if err := updating.NewUpdater(res, false, false).Update(o, n); err != nil {
		t.Fatal(err)
	}
	if len(o.Labels) != 1 || o.Labels["c"] != "3" {
		t.Fatalf("expected Labels to be replaced by {c:3}, got %v", o.Labels)
	}
	// SubMap holds a type that has an always_full field, but is not always_full.
	if len(o.SubMap) != 2 || o.SubMap["x"] == nil || o.SubMap["y"] == nil {
		t.Fatalf("expected SubMap to be merged, got %v", o.SubMap)
	}
	// The flag set by code still works on a map without the model option.
	res2 := decoratedResources()
	in := res2.Introspector()
	if _, err := in.Inspect(&testtypes.TestDecorated{}); err != nil {
		t.Fatal(err)
	}
	if err := in.Decorators().AddAlwayOverwriteDecorator("testdecorated.submap"); err != nil {
		t.Fatal(err)
	}
	o.SubMap = map[string]*testtypes.TestDecoratedSub{"x": {SubId: "x"}}
	n.SubMap = map[string]*testtypes.TestDecoratedSub{"y": {SubId: "y"}}
	if err := updating.NewUpdater(res2, false, false).Update(o, n); err != nil {
		t.Fatal(err)
	}
	if len(o.SubMap) != 1 || o.SubMap["y"] == nil {
		t.Fatalf("expected SubMap to be replaced, got %v", o.SubMap)
	}
}
