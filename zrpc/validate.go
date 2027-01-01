package zrpc

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/zeromicro/go-zero/core/errorx"
)

const (
	confTagKey      = "json"
	confTagIgnore   = "-"
	confTagOptional = "optional"
)

var clientConfType = reflect.TypeOf(RpcClientConf{})

// ValidateClientConfs checks every RpcClientConf inside the given config, including the ones in
// nested structs, pointers, slices and maps, and reports all the ones that don't tell where
// the rpc server is, together with their config keys.
// Nil pointers and absent fields that are tagged as optional are skipped.
//
// It can be called in the Validate method of the config, to fail on loading the config:
//
//	func (c Config) Validate() error {
//		return zrpc.ValidateClientConfs(c)
//	}
//
// If the config embeds RpcServerConf, call c.RpcServerConf.Validate() in it as well,
// because it's shadowed by the Validate method of the config.
func ValidateClientConfs(c any) error {
	var be errorx.BatchError
	validateClientConfs(reflect.ValueOf(c), "", &be)
	return be.Err()
}

func validateClientConfs(v reflect.Value, key string, be *errorx.BatchError) {
	switch v.Kind() {
	case reflect.Ptr, reflect.Interface:
		if !v.IsNil() {
			validateClientConfs(v.Elem(), key, be)
		}
	case reflect.Struct:
		if v.Type() != clientConfType {
			validateStructClientConfs(v, key, be)
		} else if err := v.Interface().(RpcClientConf).validateTarget(); err != nil {
			be.Add(fmt.Errorf("rpc client config %q: %w", key, err))
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			validateClientConfs(v.Index(i), fmt.Sprintf("%s[%d]", key, i), be)
		}
	case reflect.Map:
		keys := v.MapKeys()
		sort.Slice(keys, func(i, j int) bool {
			return fmt.Sprint(keys[i]) < fmt.Sprint(keys[j])
		})
		for _, k := range keys {
			validateClientConfs(v.MapIndex(k), fmt.Sprintf("%s[%v]", key, k), be)
		}
	}
}

func validateStructClientConfs(v reflect.Value, key string, be *errorx.BatchError) {
	tp := v.Type()
	for i := 0; i < tp.NumField(); i++ {
		field := tp.Field(i)
		if !field.IsExported() {
			continue
		}

		name, optional := parseConfTag(field)
		if name == confTagIgnore || optional && isAbsent(v.Field(i)) {
			continue
		}

		fieldKey := key
		// the fields of anonymous structs are flattened in config files
		if !field.Anonymous {
			if len(fieldKey) > 0 {
				fieldKey += "."
			}
			fieldKey += name
		}
		validateClientConfs(v.Field(i), fieldKey, be)
	}
}

// isAbsent checks if the given optional field is not configured.
func isAbsent(v reflect.Value) bool {
	if v.Type() == clientConfType {
		// default values might be filled, only check the settings that matter.
		return !v.Interface().(RpcClientConf).hasTarget()
	}

	return v.IsZero()
}

func parseConfTag(field reflect.StructField) (name string, optional bool) {
	segments := strings.Split(field.Tag.Get(confTagKey), ",")
	name = strings.TrimSpace(segments[0])
	if len(name) == 0 {
		name = field.Name
	}

	for _, segment := range segments[1:] {
		if strings.HasPrefix(strings.TrimSpace(segment), confTagOptional) {
			optional = true
			break
		}
	}

	return name, optional
}
