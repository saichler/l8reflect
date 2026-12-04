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

// This file reads the decorators a model declares in its .proto file
// (l8types decorators.proto) and adds them to the type's node.

package introspecting

import (
	"errors"
	"reflect"
	"strings"

	"github.com/saichler/l8types/go/types/l8reflect"
	strings2 "github.com/saichler/l8utils/go/utils/strings"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// keyDecoratorTypes are the decorators whose fields form a key, in key order.
var keyDecoratorTypes = []l8reflect.L8DecoratorType{
	l8reflect.L8DecoratorType_Primary,
	l8reflect.L8DecoratorType_Unique,
	l8reflect.L8DecoratorType_NonUnique,
}

// modelDecorators returns the decorators declared in the .proto file of a
// generated type, as lists of Go field names: keys in position order, and the
// fields that have AlwaysFull, Aimask or Operational. A type that is not a
// proto message, or declares none, returns an empty map. A key with a repeated
// or a missing position is an error in the model, and so is an operational
// field that is part of a key or is a time series.
func modelDecorators(_type reflect.Type) (map[l8reflect.L8DecoratorType][]string, error) {
	result := make(map[l8reflect.L8DecoratorType][]string)
	msg, ok := reflect.New(_type).Interface().(proto.Message)
	if !ok {
		return result, nil
	}
	fields := msg.ProtoReflect().Descriptor().Fields()
	positions := make(map[l8reflect.L8DecoratorType]map[int32]string)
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
		keyPositions := []int32{
			proto.GetExtension(opts, l8reflect.E_PrimaryKey).(int32),
			proto.GetExtension(opts, l8reflect.E_UniqueKey).(int32),
			proto.GetExtension(opts, l8reflect.E_NonUniqueKey).(int32),
		}
		for k, position := range keyPositions {
			if err := addKeyPosition(positions, keyDecoratorTypes[k], position, goField.Name, _type.Name()); err != nil {
				return nil, err
			}
		}
		if proto.GetExtension(opts, l8reflect.E_AlwaysFull).(bool) {
			result[l8reflect.L8DecoratorType_AlwaysFull] = append(result[l8reflect.L8DecoratorType_AlwaysFull], goField.Name)
		}
		if proto.GetExtension(opts, l8reflect.E_Aimask).(bool) {
			result[l8reflect.L8DecoratorType_Aimask] = append(result[l8reflect.L8DecoratorType_Aimask], goField.Name)
		}
		if proto.GetExtension(opts, l8reflect.E_Operational).(bool) {
			if err := checkOperational(fd, keyPositions, goField.Name, _type.Name()); err != nil {
				return nil, err
			}
			result[l8reflect.L8DecoratorType_Operational] = append(result[l8reflect.L8DecoratorType_Operational], goField.Name)
		}
	}
	for decoratorType, byPosition := range positions {
		keyFields := make([]string, len(byPosition))
		for position, fieldName := range byPosition {
			if int(position) > len(byPosition) {
				return nil, errors.New(strings2.New(keyName(decoratorType), " of ", _type.Name(),
					" has position ", int(position), " on ", fieldName, ", but only ", len(byPosition), " fields").String())
			}
			keyFields[position-1] = fieldName
		}
		result[decoratorType] = keyFields
	}
	return result, nil
}

// checkOperational rejects an operational field that the ORM can't leave
// empty or never writes: a key field, or a time series.
func checkOperational(fd protoreflect.FieldDescriptor, keyPositions []int32, fieldName, typeName string) error {
	for k, position := range keyPositions {
		if position != 0 {
			return errors.New(strings2.New(fieldName, " of ", typeName, " is operational and part of the ",
				keyName(keyDecoratorTypes[k])).String())
		}
	}
	if fd.Message() != nil && fd.Message().Name() == timeSeriesType {
		return errors.New(strings2.New(fieldName, " of ", typeName,
			" is operational and a time series, which is never in the relational tables").String())
	}
	return nil
}

// timeSeriesType is the point type of a time-series field.
const timeSeriesType = "L8TimeSeriesPoint"

// addKeyPosition records a field's position in a key. 0 is not part of the key.
func addKeyPosition(positions map[l8reflect.L8DecoratorType]map[int32]string, decoratorType l8reflect.L8DecoratorType,
	position int32, fieldName, typeName string) error {
	if position == 0 {
		return nil
	}
	if position < 0 {
		return errors.New(strings2.New(keyName(decoratorType), " of ", typeName, " has a negative position on ", fieldName).String())
	}
	byPosition, ok := positions[decoratorType]
	if !ok {
		byPosition = make(map[int32]string)
		positions[decoratorType] = byPosition
	}
	if other, ok := byPosition[position]; ok {
		return errors.New(strings2.New(keyName(decoratorType), " of ", typeName, " has position ", int(position),
			" on both ", other, " and ", fieldName).String())
	}
	byPosition[position] = fieldName
	return nil
}

// addModelDecorators adds the decorators declared in the .proto file of a
// generated type to its node. It panics on a model error, so a bad model is
// found when its service starts.
func addModelDecorators(_type reflect.Type, node *l8reflect.L8Node) {
	decorators, err := modelDecorators(_type)
	if err != nil {
		panic(err.Error())
	}
	for decoratorType, fields := range decorators {
		addDecorator(decoratorType, fields, node)
	}
}

// protoName returns the proto field name from a generated protobuf tag,
// e.g. "bytes,1,opt,name=employee_id,json=employeeId,proto3" -> "employee_id".
func protoName(tag string) string {
	for _, part := range strings.Split(tag, ",") {
		if strings.HasPrefix(part, "name=") {
			return part[len("name="):]
		}
	}
	return ""
}

// keyName names a key decorator in error messages.
func keyName(decoratorType l8reflect.L8DecoratorType) string {
	switch decoratorType {
	case l8reflect.L8DecoratorType_Primary:
		return "primary key"
	case l8reflect.L8DecoratorType_Unique:
		return "unique key"
	case l8reflect.L8DecoratorType_NonUnique:
		return "non-unique key"
	}
	return decoratorType.String()
}

// checkCodeKey compares a key given by code (an SLA, RegisterType) with the
// key the model declares. It returns true when the code's key should be set:
// the model declares no such key. No fields, or the same fields, keep the
// model's key; other fields are an error.
func checkCodeKey(_type reflect.Type, decoratorType l8reflect.L8DecoratorType, fields []string) (bool, error) {
	decorators, err := modelDecorators(_type)
	if err != nil {
		return false, err
	}
	modelFields, ok := decorators[decoratorType]
	if !ok {
		return true, nil
	}
	if len(fields) == 0 || sameFields(modelFields, fields) {
		return false, nil
	}
	return false, errors.New(strings2.New(keyName(decoratorType), " of ", _type.Name(), " is ",
		fieldList(modelFields), " in the model, but ", fieldList(fields), " in the code").String())
}

// sameFields reports whether two field lists are equal, in order.
func sameFields(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// fieldList formats a field list as [A B].
func fieldList(fields []string) string {
	return "[" + strings.Join(fields, " ") + "]"
}
