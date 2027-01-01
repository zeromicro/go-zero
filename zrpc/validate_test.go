package zrpc

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	zconf "github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/discov"
)

type validatedConfig struct {
	UserRpc  RpcClientConf
	OrderRpc RpcClientConf
}

func (c validatedConfig) Validate() error {
	return ValidateClientConfs(c)
}

func TestValidateClientConfs(t *testing.T) {
	valid := NewDirectClientConf([]string{"localhost:8080"}, "", "")

	type Embedded struct {
		PayRpc RpcClientConf
	}
	type group struct {
		Rpc RpcClientConf
	}

	tests := []struct {
		name string
		conf any
		keys []string
	}{
		{name: "nil"},
		{name: "nil pointer", conf: (*group)(nil)},
		{name: "not a struct", conf: 1},
		{name: "endpoints", conf: group{Rpc: valid}},
		{name: "target", conf: group{Rpc: RpcClientConf{Target: "foo"}}},
		{name: "etcd", conf: group{Rpc: NewEtcdClientConf([]string{"localhost:2379"}, "key", "", "")}},
		{name: "missing", conf: &group{}, keys: []string{"Rpc"}},
		{
			name: "etcd without key",
			conf: group{Rpc: RpcClientConf{Etcd: discov.EtcdConf{Hosts: []string{"localhost:2379"}}}},
			keys: []string{"Rpc"},
		},
		{
			name: "all missing ones are reported",
			conf: struct {
				A, B, C RpcClientConf
			}{B: valid},
			keys: []string{"A", "C"},
		},
		{
			name: "nested, tagged and embedded",
			conf: struct {
				Embedded
				Group group `json:"backend"`
			}{},
			keys: []string{"PayRpc", "backend.Rpc"},
		},
		{
			name: "pointers, slices and maps",
			conf: struct {
				Nil  *RpcClientConf
				Ptr  *RpcClientConf
				List []group
				Map  map[string]RpcClientConf
			}{
				Ptr:  &RpcClientConf{},
				List: []group{{Rpc: valid}, {}},
				Map:  map[string]RpcClientConf{"b": {}, "a": {}, "c": valid},
			},
			keys: []string{"Ptr", "List[1].Rpc", "Map[a]", "Map[b]"},
		},
		{
			name: "optional ones may be absent",
			conf: struct {
				Rpc   RpcClientConf `json:",optional"`
				Group group         `json:"group,optional"`
			}{},
		},
		{
			name: "optional but incomplete",
			conf: struct {
				Rpc RpcClientConf `json:",optional"`
			}{Rpc: RpcClientConf{Etcd: discov.EtcdConf{Key: "key"}}},
			keys: []string{"Rpc"},
		},
		{
			name: "ignored fields",
			conf: struct {
				Skipped RpcClientConf `json:"-"`
				hidden  RpcClientConf
			}{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateClientConfs(tt.conf)
			if len(tt.keys) == 0 {
				assert.NoError(t, err)
				return
			}

			assert.Error(t, err)
			lines := strings.Split(err.Error(), "\n")
			assert.Len(t, lines, len(tt.keys))
			for i, key := range tt.keys {
				assert.Contains(t, lines[i], fmt.Sprintf("rpc client config %q: ", key))
			}
		})
	}
}

func TestValidateClientConfs_Load(t *testing.T) {
	var c validatedConfig
	err := zconf.LoadFromYamlBytes([]byte(`
UserRpc:
  Endpoints:
    - localhost:8080
`), &c)
	assert.ErrorContains(t, err, `"OrderRpc"`)
	assert.NotContains(t, err.Error(), `"UserRpc"`)
}
