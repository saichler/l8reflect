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

package helping

import "github.com/saichler/l8types/go/types/l8reflect"

// AlwaysFullNode reports whether updates replace the whole value of a node:
// the node has the always-full flag (AddAlwayOverwriteDecorator, a decorator
// with no fields), or its parent's model lists its field as always_full.
func AlwaysFullNode(node *l8reflect.L8Node) bool {
	if node == nil {
		return false
	}
	if node.Decorators != nil {
		dec := node.Decorators[int32(l8reflect.L8DecoratorType_AlwaysFull)]
		if dec != nil && len(dec.Fields) == 0 {
			return true
		}
	}
	return FieldHasDecorator(node.Parent, l8reflect.L8DecoratorType_AlwaysFull, node.FieldName)
}

// FieldHasDecorator reports whether a type's node lists fieldName in its
// decorator of the given type.
func FieldHasDecorator(node *l8reflect.L8Node, decoratorType l8reflect.L8DecoratorType, fieldName string) bool {
	if node == nil || node.Decorators == nil {
		return false
	}
	dec := node.Decorators[int32(decoratorType)]
	if dec == nil {
		return false
	}
	for _, f := range dec.Fields {
		if f == fieldName {
			return true
		}
	}
	return false
}
