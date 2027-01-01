package zrpc

import (
	"testing"

	"github.com/stretchr/testify/assert"
	zconf "github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/discov"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc/internal/balancer/p2c"
)

func TestRpcClientConf(t *testing.T) {
	t.Run("direct", func(t *testing.T) {
		conf := NewDirectClientConf([]string{"localhost:1234"}, "foo", "bar")
		assert.True(t, conf.HasCredential())
	})

	t.Run("etcd", func(t *testing.T) {
		conf := NewEtcdClientConf([]string{"localhost:1234", "localhost:5678"},
			"key", "foo", "bar")
		assert.True(t, conf.HasCredential())
	})

	t.Run("etcd with account", func(t *testing.T) {
		conf := NewEtcdClientConf([]string{"localhost:1234", "localhost:5678"},
			"key", "foo", "bar")
		conf.Etcd.User = "user"
		conf.Etcd.Pass = "pass"
		_, err := conf.BuildTarget()
		assert.NoError(t, err)
	})

	t.Run("etcd with tls", func(t *testing.T) {
		conf := NewEtcdClientConf([]string{"localhost:1234", "localhost:5678"},
			"key", "foo", "bar")
		conf.Etcd.CertFile = "cert"
		conf.Etcd.CertKeyFile = "key"
		conf.Etcd.CACertFile = "ca"
		_, err := conf.BuildTarget()
		assert.Error(t, err)
	})

	t.Run("missing config", func(t *testing.T) {
		var conf RpcClientConf
		_, err := conf.BuildTarget()
		assert.ErrorContains(t, err, "one of Endpoints, Target or Etcd must be set")
		assert.ErrorIs(t, err, conf.Etcd.Validate())
	})

	t.Run("etcd without key", func(t *testing.T) {
		conf := NewEtcdClientConf([]string{"localhost:1234"}, "", "", "")
		_, err := conf.BuildTarget()
		assert.ErrorContains(t, err, "invalid Etcd in rpc client config")
		assert.ErrorIs(t, err, conf.Etcd.Validate())
	})

	t.Run("default balancer name", func(t *testing.T) {
		var conf RpcClientConf
		err := zconf.FillDefault(&conf)
		assert.NoError(t, err)
		assert.Equal(t, p2c.Name, conf.BalancerName)
	})
}

func TestRpcServerConf(t *testing.T) {
	conf := RpcServerConf{
		ServiceConf: service.ServiceConf{},
		ListenOn:    "",
		Etcd: discov.EtcdConf{
			Hosts: []string{"localhost:1234"},
			Key:   "key",
		},
		Auth: true,
		Redis: redis.RedisKeyConf{
			RedisConf: redis.RedisConf{
				Type: redis.NodeType,
			},
			Key: "foo",
		},
		StrictControl: false,
		Timeout:       0,
		CpuThreshold:  0,
	}
	assert.True(t, conf.HasEtcd())
	assert.NotNil(t, conf.Validate())
	conf.Redis.Host = "localhost:5678"
	assert.Nil(t, conf.Validate())
}
