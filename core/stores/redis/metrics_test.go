package redis

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/client_golang/prometheus/testutil"
	red "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	zprom "github.com/zeromicro/go-zero/core/prometheus"
	"github.com/zeromicro/go-zero/core/stringx"
)

func TestRedisMetric(t *testing.T) {
	zprom.Enable()
	// Each run needs a fresh label because the vectors are process-wide.
	cmd := "test-" + stringx.Rand()
	metricReqDur.Observe(8, cmd)
	metricReqErr.Inc(cmd, "internal-error")
	metricSlowCount.Inc(cmd)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	promhttp.HandlerFor(prometheus.DefaultGatherer, promhttp.HandlerOpts{}).ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	content := rec.Body.String()
	assert.Contains(t, content, "redis_client_requests_duration_ms_sum{command=\""+cmd+"\"} 8\n")
	assert.Contains(t, content, "redis_client_requests_duration_ms_count{command=\""+cmd+"\"} 1\n")
	assert.Contains(t, content, "redis_client_requests_error_total{command=\""+cmd+"\",error=\"internal-error\"} 1\n")
	assert.Contains(t, content, "redis_client_requests_slow_total{command=\""+cmd+"\"} 1\n")
}

func Test_newCollector(t *testing.T) {
	prometheus.Unregister(connCollector)
	defer prometheus.MustRegister(connCollector)
	c := newCollector()
	defer prometheus.Unregister(c)
	c.registerClient(&statGetter{
		clientType: "node",
		key:        "test1",
		poolSize:   10,
		poolStats: func() *red.PoolStats {
			return &red.PoolStats{
				Hits:       10000,
				Misses:     10,
				Timeouts:   5,
				TotalConns: 100,
				IdleConns:  20,
				StaleConns: 1,
			}
		},
	})
	c.registerClient(&statGetter{
		clientType: "node",
		key:        "test2",
		poolSize:   11,
		poolStats: func() *red.PoolStats {
			return &red.PoolStats{
				Hits:       10001,
				Misses:     11,
				Timeouts:   6,
				TotalConns: 101,
				IdleConns:  21,
				StaleConns: 2,
			}
		},
	})
	c.registerClient(&statGetter{
		clientType: "cluster",
		key:        "test3",
		poolSize:   5,
		poolStats: func() *red.PoolStats {
			return &red.PoolStats{
				Hits:       20000,
				Misses:     20,
				Timeouts:   10,
				TotalConns: 200,
				IdleConns:  40,
				StaleConns: 2,
			}
		},
	})
	val := `
		# HELP redis_client_pool_conn_idle_current Current number of idle connections in the pool
		# TYPE redis_client_pool_conn_idle_current gauge
		redis_client_pool_conn_idle_current{client_type="cluster",key="test3"} 40
		redis_client_pool_conn_idle_current{client_type="node",key="test1"} 20
		redis_client_pool_conn_idle_current{client_type="node",key="test2"} 21
	 	# HELP redis_client_pool_conn_max Max number of connections in the pool
	 	# TYPE redis_client_pool_conn_max counter
		redis_client_pool_conn_max{client_type="cluster",key="test3"} 5
	 	redis_client_pool_conn_max{client_type="node",key="test1"} 10
		redis_client_pool_conn_max{client_type="node",key="test2"} 11
	 	# HELP redis_client_pool_conn_stale_total Number of times a connection was removed from the pool because it was stale
	 	# TYPE redis_client_pool_conn_stale_total counter
		redis_client_pool_conn_stale_total{client_type="cluster",key="test3"} 2
	 	redis_client_pool_conn_stale_total{client_type="node",key="test1"} 1
		redis_client_pool_conn_stale_total{client_type="node",key="test2"} 2
	 	# HELP redis_client_pool_conn_total_current Current number of connections in the pool
	 	# TYPE redis_client_pool_conn_total_current gauge
		redis_client_pool_conn_total_current{client_type="cluster",key="test3"} 200
	 	redis_client_pool_conn_total_current{client_type="node",key="test1"} 100
		redis_client_pool_conn_total_current{client_type="node",key="test2"} 101
	 	# HELP redis_client_pool_hit_total Number of times a connection was found in the pool
	 	# TYPE redis_client_pool_hit_total counter
		redis_client_pool_hit_total{client_type="cluster",key="test3"} 20000
	 	redis_client_pool_hit_total{client_type="node",key="test1"} 10000
		redis_client_pool_hit_total{client_type="node",key="test2"} 10001
	 	# HELP redis_client_pool_miss_total Number of times a connection was not found in the pool
	 	# TYPE redis_client_pool_miss_total counter
		redis_client_pool_miss_total{client_type="cluster",key="test3"} 20
	 	redis_client_pool_miss_total{client_type="node",key="test1"} 10
		redis_client_pool_miss_total{client_type="node",key="test2"} 11
	 	# HELP redis_client_pool_timeout_total Number of times a timeout occurred when looking for a connection in the pool
	 	# TYPE redis_client_pool_timeout_total counter
		redis_client_pool_timeout_total{client_type="cluster",key="test3"} 10
	 	redis_client_pool_timeout_total{client_type="node",key="test1"} 5
		redis_client_pool_timeout_total{client_type="node",key="test2"} 6
`

	err := testutil.CollectAndCompare(c, strings.NewReader(val))
	assert.NoError(t, err)
}
