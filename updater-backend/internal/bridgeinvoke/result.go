// Package bridgeinvoke містить чисту (без cgo) логіку розпакування результатів reflect-виклику методу.
package bridgeinvoke

import "reflect"

// ExtractResults розпаковує повернені значення методу (як повертає reflect.Value.Call) у пару (result, errVal).
func ExtractResults(out []reflect.Value) (result any, errVal error) {
	errType := reflect.TypeOf((*error)(nil)).Elem()
	for _, v := range out {
		if v.Type().Implements(errType) {
			switch v.Kind() {
			case reflect.Interface, reflect.Pointer, reflect.Slice, reflect.Map, reflect.Chan, reflect.Func:
				if !v.IsNil() {
					errVal = v.Interface().(error)
				}
			default:
				errVal = v.Interface().(error)
			}
			continue
		}
		result = v.Interface()
	}
	return result, errVal
}
