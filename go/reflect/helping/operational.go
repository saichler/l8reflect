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

// This file reads the Operational decorator: live state that the ORM never
// writes to the database (l8types decorators.proto, "operational").

package helping

import (
	"fmt"
	"reflect"

	"github.com/saichler/l8types/go/types/l8reflect"
)

// OperationalNode reports whether a node's field is operational: its parent's
// model lists the field as operational.
func OperationalNode(node *l8reflect.L8Node) bool {
	if node == nil {
		return false
	}
	return FieldHasDecorator(node.Parent, l8reflect.L8DecoratorType_Operational, node.FieldName)
}

// OperationalField reports whether a type's node lists attrName as operational.
func OperationalField(node *l8reflect.L8Node, attrName string) bool {
	return FieldHasDecorator(node, l8reflect.L8DecoratorType_Operational, attrName)
}

// CopyOperational copies the operational fields of from into to, two
// instances of the type node describes. It walks nested messages, map entries
// matched by map key, and list entries matched by primary key (by index when
// the element type has none). Entries that exist in only one of them are left
// as they are.
func CopyOperational(node *l8reflect.L8Node, from, to interface{}) {
	fromValue := structValue(reflect.ValueOf(from))
	toValue := structValue(reflect.ValueOf(to))
	if node == nil || !fromValue.IsValid() || !toValue.IsValid() || fromValue.Type() != toValue.Type() {
		return
	}
	copyOperational(node, fromValue, toValue)
}

// structValue returns the struct a pointer points to, or an invalid value.
func structValue(value reflect.Value) reflect.Value {
	if !value.IsValid() || value.Kind() != reflect.Ptr || value.IsNil() {
		return reflect.Value{}
	}
	value = value.Elem()
	if value.Kind() != reflect.Struct {
		return reflect.Value{}
	}
	return value
}

func copyOperational(node *l8reflect.L8Node, from, to reflect.Value) {
	for attrName, attrNode := range node.Attributes {
		fromField := from.FieldByName(attrName)
		toField := to.FieldByName(attrName)
		if !fromField.IsValid() || !toField.IsValid() || !toField.CanSet() {
			continue
		}
		if OperationalField(node, attrName) {
			toField.Set(fromField)
			continue
		}
		if !attrNode.IsStruct {
			continue
		}
		if attrNode.IsMap {
			copyOperationalMap(attrNode, fromField, toField)
		} else if attrNode.IsSlice {
			copyOperationalSlice(attrNode, fromField, toField)
		} else {
			copyOperationalStruct(attrNode, fromField, toField)
		}
	}
}

// copyOperationalStruct walks into a nested message present in both.
func copyOperationalStruct(node *l8reflect.L8Node, from, to reflect.Value) {
	fromValue := structValue(from)
	toValue := structValue(to)
	if fromValue.IsValid() && toValue.IsValid() {
		copyOperational(node, fromValue, toValue)
	}
}

// copyOperationalMap walks into the entries present in both maps.
func copyOperationalMap(node *l8reflect.L8Node, from, to reflect.Value) {
	if from.IsNil() || to.IsNil() {
		return
	}
	for _, key := range to.MapKeys() {
		fromEntry := from.MapIndex(key)
		if fromEntry.IsValid() {
			copyOperationalStruct(node, fromEntry, to.MapIndex(key))
		}
	}
}

// copyOperationalSlice walks into the elements present in both lists.
func copyOperationalSlice(node *l8reflect.L8Node, from, to reflect.Value) {
	keyFields := primaryKeyFields(node)
	if len(keyFields) == 0 {
		for i := 0; i < to.Len() && i < from.Len(); i++ {
			copyOperationalStruct(node, from.Index(i), to.Index(i))
		}
		return
	}
	byKey := make(map[string]reflect.Value, from.Len())
	for i := 0; i < from.Len(); i++ {
		if key, ok := elementKey(from.Index(i), keyFields); ok {
			byKey[key] = from.Index(i)
		}
	}
	for i := 0; i < to.Len(); i++ {
		key, ok := elementKey(to.Index(i), keyFields)
		if !ok {
			continue
		}
		if fromElem, found := byKey[key]; found {
			copyOperationalStruct(node, fromElem, to.Index(i))
		}
	}
}

// primaryKeyFields returns the primary key fields of a type's node.
func primaryKeyFields(node *l8reflect.L8Node) []string {
	if node.Decorators == nil {
		return nil
	}
	dec := node.Decorators[int32(l8reflect.L8DecoratorType_Primary)]
	if dec == nil {
		return nil
	}
	return dec.Fields
}

// elementKey joins the primary key values of a list element.
func elementKey(elem reflect.Value, keyFields []string) (string, bool) {
	value := structValue(elem)
	if !value.IsValid() {
		return "", false
	}
	key := ""
	for _, name := range keyFields {
		field := value.FieldByName(name)
		if !field.IsValid() {
			return "", false
		}
		key += fmt.Sprint(field.Interface()) + "\x00"
	}
	return key, true
}
