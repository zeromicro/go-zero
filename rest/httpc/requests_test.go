package httpc

import (
	"context"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	nurl "net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	ztrace "github.com/zeromicro/go-zero/core/trace"
	"github.com/zeromicro/go-zero/core/trace/tracetest"
	"github.com/zeromicro/go-zero/rest/httpx"
	"github.com/zeromicro/go-zero/rest/internal/header"
	"github.com/zeromicro/go-zero/rest/router"
	tcodes "go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestDoRequest(t *testing.T) {
	ztrace.StartAgent(ztrace.Config{
		Name:         "go-zero-test",
		Endpoint:     "http://localhost:14268",
		OtlpHttpPath: "/v1/traces",
		Batcher:      "otlphttp",
		Sampler:      1.0,
	})
	defer ztrace.StopAgent()

	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	}))
	defer svr.Close()
	req, err := http.NewRequest(http.MethodGet, svr.URL, nil)
	assert.Nil(t, err)
	resp, err := DoRequest(req)
	assert.Nil(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	spanContext := trace.SpanContextFromContext(resp.Request.Context())
	assert.True(t, spanContext.IsValid())
}

func TestDoRequest_NotFound(t *testing.T) {
	svr := httptest.NewServer(http.NotFoundHandler())
	defer svr.Close()
	req, err := http.NewRequest(http.MethodPost, svr.URL, nil)
	assert.Nil(t, err)
	req.Header.Set(header.ContentType, header.ContentTypeJson)
	resp, err := DoRequest(req)
	assert.Nil(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestDoRequest_Moved(t *testing.T) {
	svr := httptest.NewServer(http.RedirectHandler("/foo", http.StatusMovedPermanently))
	defer svr.Close()
	req, err := http.NewRequest(http.MethodGet, svr.URL, nil)
	assert.Nil(t, err)
	_, err = DoRequest(req)
	// too many redirects
	assert.NotNil(t, err)
}

func TestDo(t *testing.T) {
	me := tracetest.NewInMemoryExporter(t)
	type Data struct {
		Key    string `path:"key"`
		Value  int    `form:"value"`
		Header string `header:"X-Header"`
		Body   string `json:"body"`
	}

	rt := router.NewRouter()
	err := rt.Handle(http.MethodPost, "/nodes/:key",
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req Data
			assert.Nil(t, httpx.Parse(r, &req))
		}))
	assert.Nil(t, err)

	svr := httptest.NewServer(http.HandlerFunc(rt.ServeHTTP))
	defer svr.Close()

	data := Data{
		Key:    "foo",
		Value:  10,
		Header: "my-header",
		Body:   "my body",
	}
	resp, err := Do(context.Background(), http.MethodPost, svr.URL+"/nodes/:key", data)
	assert.Nil(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, 1, len(me.GetSpans()))
	span := me.GetSpans()[0].Snapshot()
	assert.Equal(t, sdktrace.Status{
		Code: tcodes.Unset,
	}, span.Status())
	assert.Equal(t, 0, len(span.Events()))
	assert.Equal(t, 7, len(span.Attributes()))
}

func TestDo_Ptr(t *testing.T) {
	type Data struct {
		Key    string `path:"key"`
		Value  int    `form:"value"`
		Header string `header:"X-Header"`
		Body   string `json:"body"`
	}

	rt := router.NewRouter()
	err := rt.Handle(http.MethodPost, "/nodes/:key",
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req Data
			assert.Nil(t, httpx.Parse(r, &req))
			assert.Equal(t, "foo", req.Key)
			assert.Equal(t, 10, req.Value)
			assert.Equal(t, "my-header", req.Header)
			assert.Equal(t, "my body", req.Body)
		}))
	assert.Nil(t, err)

	svr := httptest.NewServer(http.HandlerFunc(rt.ServeHTTP))
	defer svr.Close()

	data := &Data{
		Key:    "foo",
		Value:  10,
		Header: "my-header",
		Body:   "my body",
	}
	resp, err := Do(context.Background(), http.MethodPost, svr.URL+"/nodes/:key", data)
	assert.Nil(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestDo_PtrFields(t *testing.T) {
	type Data struct {
		ID    *int64     `path:"id"`
		Page  *int       `form:"page,optional"`
		Since *time.Time `form:"since,optional"`
		Token *string    `header:"X-Token,optional"`
	}

	var got Data
	rt := router.NewRouter()
	assert.Nil(t, rt.Handle(http.MethodPost, "/nodes/:id",
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = Data{}
			assert.Nil(t, httpx.Parse(r, &got))
			_, ok := r.Header["X-Token"]
			assert.Equal(t, got.Token != nil, ok)
			assert.Equal(t, got.Page != nil, r.URL.Query().Has("page"))
			assert.False(t, r.URL.Query().Has("since"))
		})))
	svr := httptest.NewServer(rt)
	defer svr.Close()

	id, page, token := int64(1), 0, "foo"
	for _, data := range []Data{
		{ID: &id, Page: &page, Token: &token},
		{ID: &id},
	} {
		resp, err := Do(context.Background(), http.MethodPost, svr.URL+"/nodes/:id", data)
		assert.Nil(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, data, got)
	}

	_, err := Do(context.Background(), http.MethodPost, svr.URL+"/nodes/:id", struct {
		ID *int64 `path:"id,optional"`
	}{})
	assert.ErrorContains(t, err, `empty path variable "id"`)
}

func TestDo_SliceFields(t *testing.T) {
	type Data struct {
		Names []string  `form:"names"`
		IDs   []int64   `form:"ids,optional"`
		Rates []float64 `form:"rates,optional"`
	}

	var got Data
	rt := router.NewRouter()
	assert.Nil(t, rt.Handle(http.MethodGet, "/nodes",
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = Data{}
			assert.Nil(t, httpx.Parse(r, &got))
		})))
	svr := httptest.NewServer(rt)
	defer svr.Close()

	for _, data := range []Data{
		{Names: []string{"foo", "bar,baz"}, IDs: []int64{1, 2}, Rates: []float64{0.5, 1e21}},
		{Names: []string{"foo"}, IDs: []int64{1}},
		{Names: []string{"foo"}},
	} {
		resp, err := Do(context.Background(), http.MethodGet, svr.URL+"/nodes", data)
		assert.Nil(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, data, got)
	}
}

func TestFormatValue(t *testing.T) {
	type recursive *recursive
	var cycle recursive
	cycle = &cycle

	num, price, timeout := 1, 1e6, time.Second
	pnum := &num
	var nilNum *int
	var nilTime *time.Time

	tests := []struct {
		name   string
		value  any
		expect string
		ok     bool
	}{
		{"int", num, "1", true},
		{"pointer", &num, "1", true},
		{"pointer to pointer", &pnum, "1", true},
		{"float", price, "1e+06", true},
		{"float pointer", &price, "1e+06", true},
		{"stringer pointer", &timeout, "1s", true},
		{"methods on the pointer", big.NewFloat(1.23456789012), "1.23456789012", true},
		{"error pointer", &http.MaxBytesError{}, "http: request body too large", true},
		{"pointer cycle", cycle, "", false},
		{"nil", nil, "", false},
		{"nil pointer", nilNum, "", false},
		{"pointer to nil pointer", &nilTime, "", false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value, ok := formatValue(test.value)
			assert.Equal(t, test.expect, value)
			assert.Equal(t, test.ok, ok)
		})
	}
}

func TestBuildFormQuery(t *testing.T) {
	num := 1
	ids := []int{1, 2}
	var nilIDs *[]int

	tests := []struct {
		name   string
		value  any
		expect string
	}{
		{"int", num, "v=1"},
		{"slice", []string{"foo", "", "b&r"}, "v=foo&v=&v=b%26r"},
		{"slice pointer", &ids, "v=1&v=2"},
		{"slice of pointers", []*int{&num, nil}, "v=1"},
		{"slice of any", []any{num, "foo", nil}, "v=1&v=foo"},
		{"slice of stringers", []time.Duration{time.Second, time.Minute}, "v=1s&v=1m0s"},
		{"slice with methods", net.IPv4(127, 0, 0, 1), "v=127.0.0.1"},
		{"array", [2]bool{true, false}, "v=true&v=false"},
		{"empty slice", []string{}, ""},
		{"nil slice pointer", nilIDs, ""},
		{"nil", nil, ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			query := buildFormQuery(&nurl.URL{}, map[string]any{"v": test.value})
			assert.Equal(t, test.expect, query)
		})
	}
}

func TestDo_BadRequest(t *testing.T) {
	_, err := Do(context.Background(), http.MethodPost, ":/nodes/:key", nil)
	assert.NotNil(t, err)

	val1 := struct {
		Value string `json:"value,options=[a,b]"`
	}{
		Value: "c",
	}
	_, err = Do(context.Background(), http.MethodPost, "/nodes/:key", val1)
	assert.NotNil(t, err)

	val2 := struct {
		Value string `path:"val"`
	}{
		Value: "",
	}
	_, err = Do(context.Background(), http.MethodPost, "/nodes/:key", val2)
	assert.NotNil(t, err)

	val3 := struct {
		Value string `path:"key"`
		Body  string `json:"body"`
	}{
		Value: "foo",
	}
	_, err = Do(context.Background(), http.MethodGet, "/nodes/:key", val3)
	assert.NotNil(t, err)

	_, err = Do(context.Background(), "\n", "rtmp://nodes", nil)
	assert.NotNil(t, err)

	val4 := struct {
		Value string `path:"val"`
	}{
		Value: "",
	}
	_, err = Do(context.Background(), http.MethodPost, "/nodes/:val", val4)
	assert.NotNil(t, err)

	val5 := struct {
		Value   string `path:"val"`
		Another int    `path:"foo"`
	}{
		Value:   "1",
		Another: 2,
	}
	_, err = Do(context.Background(), http.MethodPost, "/nodes/:val", val5)
	assert.NotNil(t, err)
}

func TestDo_Json(t *testing.T) {
	type Data struct {
		Key    string   `path:"key"`
		Value  int      `form:"value"`
		Header string   `header:"X-Header"`
		Body   chan int `json:"body"`
	}

	rt := router.NewRouter()
	err := rt.Handle(http.MethodPost, "/nodes/:key",
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req Data
			assert.Nil(t, httpx.Parse(r, &req))
		}))
	assert.Nil(t, err)

	svr := httptest.NewServer(http.HandlerFunc(rt.ServeHTTP))
	defer svr.Close()

	data := Data{
		Key:    "foo",
		Value:  10,
		Header: "my-header",
		Body:   make(chan int),
	}
	_, err = Do(context.Background(), http.MethodPost, svr.URL+"/nodes/:key", data)
	assert.NotNil(t, err)
}

func TestDo_WithClientHttpTrace(t *testing.T) {
	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer svr.Close()

	enter := false
	_, err := Do(httptrace.WithClientTrace(context.Background(),
		&httptrace.ClientTrace{
			GetConn: func(hostPort string) {
				assert.Equal(t, "127.0.0.1", strings.Split(hostPort, ":")[0])
				enter = true
			},
		}), http.MethodGet, svr.URL, nil)
	assert.Nil(t, err)
	assert.True(t, enter)
}

func TestBuildRequestWithBody(t *testing.T) {
	testBody := struct {
		Key   string `json:"key"`
		Value int    `json:"value"`
	}{
		Key:   "foo",
		Value: 10,
	}

	testcases := []struct {
		testName  string
		method    string
		url       string
		body      any
		wantedErr error
	}{
		{
			testName:  "GET Request with Body",
			method:    http.MethodGet,
			url:       "/ping",
			body:      testBody,
			wantedErr: ErrGetWithBody,
		},
		{
			testName:  "GET Request without Body",
			method:    http.MethodGet,
			url:       "/ping",
			body:      nil,
			wantedErr: nil,
		},
		{
			testName:  "HEAD Request with Body",
			method:    http.MethodHead,
			url:       "/ping",
			body:      testBody,
			wantedErr: ErrHeadWithBody,
		},
		{
			testName:  "HEAD Request without Body",
			method:    http.MethodHead,
			url:       "/ping",
			body:      nil,
			wantedErr: nil,
		},
		{
			testName:  "POST Request with Body",
			method:    http.MethodPost,
			url:       "/ping",
			body:      testBody,
			wantedErr: nil,
		},
		{
			testName:  "PUT Request with Body",
			method:    http.MethodPut,
			url:       "/ping",
			body:      testBody,
			wantedErr: nil,
		},
		{
			testName:  "PATCH Request with Body",
			method:    http.MethodPatch,
			url:       "/ping",
			body:      testBody,
			wantedErr: nil,
		},
		{
			testName:  "DELETE Request with Body",
			method:    http.MethodDelete,
			url:       "/ping",
			body:      testBody,
			wantedErr: nil,
		},
		{
			testName:  "CONNECT Request with Body",
			method:    http.MethodConnect,
			url:       "/ping",
			body:      testBody,
			wantedErr: nil,
		},
		{
			testName:  "OPTIONS Request with Body",
			method:    http.MethodOptions,
			url:       "/ping",
			body:      testBody,
			wantedErr: nil,
		},
		{
			testName:  "TRACE Request with Body",
			method:    http.MethodTrace,
			url:       "/ping",
			body:      testBody,
			wantedErr: nil,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.testName, func(t *testing.T) {
			_, err := buildRequest(context.Background(), tc.method, tc.url, tc.body)
			assert.Equal(t, tc.wantedErr, err)
		})
	}
}
