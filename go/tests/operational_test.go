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
	"testing"

	"github.com/saichler/l8reflect/go/reflect/helping"
	"github.com/saichler/l8types/go/testtypes"
	"github.com/saichler/l8types/go/types/l8reflect"
)

func TestOperationalOnNode(t *testing.T) {
	// The sub type is inspected first, so the fields that hold it are copies
	// of its node, and each copy must carry its Operational list.
	in := newDecoratedIntrospector()
	if _, err := in.Inspect(&testtypes.TestOperationalSub{}); err != nil {
		t.Fatal(err)
	}
	node, err := in.Inspect(&testtypes.TestOperational{})
	if err != nil {
		t.Fatal(err)
	}
	expectFields(t, in, node, l8reflect.L8DecoratorType_Operational, "Status", "Load", "Live", "Counters")
	expectFields(t, in, node, l8reflect.L8DecoratorType_Primary, "OperationalId")
	for _, path := range []string{"testoperational.live", "testoperational.info", "testoperational.items", "testoperational.itemmap"} {
		sub, ok := in.Node(path)
		if !ok {
			t.Fatalf("no node for %s", path)
		}
		expectFields(t, in, sub, l8reflect.L8DecoratorType_Operational, "State")
	}

	cases := map[string]bool{
		"testoperational.status":      true,
		"testoperational.load":        true,
		"testoperational.live":        true,
		"testoperational.counters":    true,
		"testoperational.name":        false,
		"testoperational.info":        false,
		"testoperational.items":       false,
		"testoperational.info.state":  true,
		"testoperational.info.value":  false,
		"testoperational.items.state": true,
	}
	for path, want := range cases {
		n, ok := in.Node(path)
		if !ok {
			t.Fatalf("no node for %s", path)
		}
		if helping.OperationalNode(n) != want {
			t.Fatalf("%s: expected operational %v", path, want)
		}
	}
}

func TestOperationalModelErrors(t *testing.T) {
	expectPanic(t, "operational and part of the primary key", func() {
		newDecoratedIntrospector().Inspect(&testtypes.TestOperationalKey{})
	})
	expectPanic(t, "operational and a time series", func() {
		newDecoratedIntrospector().Inspect(&testtypes.TestOperationalTs{})
	})
}

func newOperational(id string, live bool) *testtypes.TestOperational {
	m := &testtypes.TestOperational{OperationalId: id, Name: "db-name"}
	m.Info = &testtypes.TestOperationalSub{SubId: "info", Value: "db-info"}
	m.Items = []*testtypes.TestOperationalSub{{SubId: "a", Value: "db-a"}, {SubId: "b", Value: "db-b"}}
	m.ItemMap = map[string]*testtypes.TestOperationalSub{"k": {SubId: "k", Value: "db-k"}}
	if live {
		m.Name = "cache-name"
		m.Status = "up"
		m.Load = 42
		m.Live = &testtypes.TestOperationalSub{SubId: "live", Value: "v", State: 1}
		m.Counters = map[string]int64{"rx": 7}
		m.Info.State = 2
		m.Info.Value = "cache-info"
		// Reversed, so the list is matched by key and not by index.
		m.Items = []*testtypes.TestOperationalSub{{SubId: "b", State: 4}, {SubId: "a", State: 3}, {SubId: "c", State: 9}}
		m.ItemMap["k"].State = 5
	}
	return m
}

func TestCopyOperational(t *testing.T) {
	in := newDecoratedIntrospector()
	node, err := in.Inspect(&testtypes.TestOperational{})
	if err != nil {
		t.Fatal(err)
	}
	cached := newOperational("1", true)
	fromDb := newOperational("1", false)
	helping.CopyOperational(node, cached, fromDb)

	if fromDb.Status != "up" || fromDb.Load != 42 || fromDb.Live == nil || fromDb.Live.State != 1 || fromDb.Counters["rx"] != 7 {
		t.Fatalf("root operational fields not copied: %+v", fromDb)
	}
	if fromDb.Name != "db-name" || fromDb.Info.Value != "db-info" {
		t.Fatalf("plain fields must keep the database value: %+v", fromDb)
	}
	if fromDb.Info.State != 2 {
		t.Fatalf("nested operational field not copied: %d", fromDb.Info.State)
	}
	if fromDb.Items[0].State != 3 || fromDb.Items[1].State != 4 || fromDb.Items[0].Value != "db-a" {
		t.Fatalf("list elements not matched by key: %+v %+v", fromDb.Items[0], fromDb.Items[1])
	}
	if len(fromDb.Items) != 2 {
		t.Fatalf("an element only in the cache must not be added, got %d", len(fromDb.Items))
	}
	if fromDb.ItemMap["k"].State != 5 || fromDb.ItemMap["k"].Value != "db-k" {
		t.Fatalf("map entry not copied: %+v", fromDb.ItemMap["k"])
	}
	// A different type, or nil, changes nothing.
	helping.CopyOperational(node, &testtypes.TestOperationalSub{State: 1}, fromDb)
	helping.CopyOperational(node, nil, fromDb)
	if fromDb.Status != "up" {
		t.Fatal("a mismatched copy changed the target")
	}
}
