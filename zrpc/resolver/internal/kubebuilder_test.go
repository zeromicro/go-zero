//go:build !no_k8s

package internal

import (
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/zrpc/resolver/internal/kube"
	"google.golang.org/grpc/resolver"
	discoveryv1 "k8s.io/api/discovery/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/rest"
	ktesting "k8s.io/client-go/testing"
	"k8s.io/client-go/tools/cache"
)

func TestKubeBuilder_Scheme(t *testing.T) {
	var b kubeBuilder
	assert.Equal(t, KubernetesScheme, b.Scheme())
}

func TestKubeBuilder_Build(t *testing.T) {
	var b kubeBuilder
	u, err := url.Parse(fmt.Sprintf("%s://%s", KubernetesScheme, "a,b"))
	assert.NoError(t, err)

	_, err = b.Build(resolver.Target{
		URL: *u,
	}, nil, resolver.BuildOptions{})
	assert.Error(t, err)

	u, err = url.Parse(fmt.Sprintf("%s://%s:9100/a:b:c", KubernetesScheme, "a,b,c,d"))
	assert.NoError(t, err)

	_, err = b.Build(resolver.Target{
		URL: *u,
	}, nil, resolver.BuildOptions{})
	assert.Error(t, err)
}

func TestKubeBuilder_BuildFormatsEndpointAddresses(t *testing.T) {
	t.Cleanup(mockKubeConfig(t))
	t.Cleanup(mockEndpointSliceEventHandler(t, nil))
	oldNewClient := newKubeClient
	t.Cleanup(func() { newKubeClient = oldNewClient })

	newKubeClient = func(*rest.Config) (kubernetes.Interface, error) {
		return k8sfake.NewSimpleClientset(
			&discoveryv1.EndpointSlice{
				ObjectMeta: v1.ObjectMeta{
					Name:      "demo-rpc-ipv4",
					Namespace: "dev",
					Labels:    map[string]string{discoveryv1.LabelServiceName: "demo-rpc"},
				},
				AddressType: discoveryv1.AddressTypeIPv4,
				Endpoints:   []discoveryv1.Endpoint{{Addresses: []string{"192.0.2.1"}}},
			},
			&discoveryv1.EndpointSlice{
				ObjectMeta: v1.ObjectMeta{
					Name:      "demo-rpc-ipv6",
					Namespace: "dev",
					Labels:    map[string]string{discoveryv1.LabelServiceName: "demo-rpc"},
				},
				AddressType: discoveryv1.AddressTypeIPv6,
				Endpoints:   []discoveryv1.Endpoint{{Addresses: []string{"2001:db8::1"}}},
			},
		), nil
	}

	u, err := url.Parse("k8s://dev/demo-rpc:8080")
	require.NoError(t, err)
	cc := new(mockedClientConn)
	var builder kubeBuilder
	r, err := builder.Build(resolver.Target{URL: *u}, cc, resolver.BuildOptions{})
	require.NoError(t, err)
	t.Cleanup(r.Close)

	assert.ElementsMatch(t, []resolver.Address{
		{Addr: "192.0.2.1:8080"},
		{Addr: "[2001:db8::1]:8080"},
	}, cc.state.Addresses)
}

func TestKubeBuilder_BuildReturnsKubeClientError(t *testing.T) {
	restoreConfig := mockKubeConfig(t)
	defer restoreConfig()

	sentinel := errors.New("kube client failed")
	oldNewClient := newKubeClient
	defer func() {
		newKubeClient = oldNewClient
	}()
	newKubeClient = func(*rest.Config) (kubernetes.Interface, error) {
		return nil, sentinel
	}

	var b kubeBuilder
	u, err := url.Parse("k8s://dev/demo-rpc:8080")
	assert.NoError(t, err)

	_, err = b.Build(resolver.Target{URL: *u}, nil, resolver.BuildOptions{})
	assert.ErrorIs(t, err, sentinel)
}

func TestKubeBuilder_BuildReturnsAddEventHandlerError(t *testing.T) {
	restoreConfig := mockKubeConfig(t)
	defer restoreConfig()

	sentinel := errors.New("add event handler failed")
	restoreHandler := mockEndpointSliceEventHandler(t, sentinel)
	defer restoreHandler()

	var b kubeBuilder
	u, err := url.Parse("k8s://dev/demo-rpc:8080")
	assert.NoError(t, err)

	_, err = b.Build(resolver.Target{URL: *u}, nil, resolver.BuildOptions{})
	assert.ErrorIs(t, err, sentinel)
}

func TestKubeBuilder_BuildWrapsFirstEndpointSliceListError(t *testing.T) {
	restore := mockKubeClient(t)
	defer restore()

	var b kubeBuilder
	u, err := url.Parse("k8s://dev/demo-rpc")
	assert.NoError(t, err)

	_, err = b.Build(resolver.Target{URL: *u}, nil, resolver.BuildOptions{})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to list EndpointSlices")
	assert.Contains(t, err.Error(), "list/watch permissions")
}

func TestKubeBuilder_BuildWrapsSecondEndpointSliceListError(t *testing.T) {
	restore := mockKubeClient(t)
	defer restore()

	var b kubeBuilder
	u, err := url.Parse("k8s://dev/demo-rpc:8080")
	assert.NoError(t, err)

	_, err = b.Build(resolver.Target{URL: *u}, nil, resolver.BuildOptions{})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to list EndpointSlices")
	assert.Contains(t, err.Error(), "list/watch permissions")
}

func TestWrapEndpointSliceListError(t *testing.T) {
	svc := kube.Service{
		Namespace: "dev",
		Name:      "demo-rpc",
	}
	forbidden := apierrors.NewForbidden(
		schema.GroupResource{Group: "discovery.k8s.io", Resource: "endpointslices"},
		svc.Name,
		fmt.Errorf("forbidden"),
	)

	err := wrapEndpointSliceListError(svc, forbidden)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "EndpointSlices")
	assert.Contains(t, err.Error(), "endpointslices.discovery.k8s.io")
	assert.Contains(t, err.Error(), "list/watch")
}

func TestWrapEndpointSliceListErrorOther(t *testing.T) {
	svc := kube.Service{
		Namespace: "dev",
		Name:      "demo-rpc",
	}
	err := errors.New("not forbidden")
	assert.Same(t, err, wrapEndpointSliceListError(svc, err))
}

func TestEndpointSliceTweakListOptions(t *testing.T) {
	var options v1.ListOptions
	endpointSliceTweakListOptions("demo-rpc")(&options)
	assert.Equal(t, serviceSelector+"demo-rpc", options.LabelSelector)
}

func mockKubeClient(t *testing.T) func() {
	t.Helper()

	restoreConfig := mockKubeConfig(t)
	oldNewClient := newKubeClient

	newKubeClient = func(*rest.Config) (kubernetes.Interface, error) {
		cli := k8sfake.NewSimpleClientset()
		cli.PrependReactor("list", "endpointslices", func(action ktesting.Action) (bool, runtime.Object, error) {
			_ = action
			return true, nil, apierrors.NewForbidden(
				schema.GroupResource{Group: "discovery.k8s.io", Resource: "endpointslices"},
				"demo-rpc",
				fmt.Errorf("forbidden"),
			)
		})
		return cli, nil
	}

	return func() {
		restoreConfig()
		newKubeClient = oldNewClient
	}
}

func mockKubeConfig(t *testing.T) func() {
	t.Helper()

	oldConfig := inClusterConfig
	inClusterConfig = func() (*rest.Config, error) {
		return &rest.Config{Host: "https://127.0.0.1"}, nil
	}

	return func() {
		inClusterConfig = oldConfig
	}
}

func mockEndpointSliceEventHandler(t *testing.T, err error) func() {
	t.Helper()

	oldAddHandler := addEndpointSliceEventHandler
	addEndpointSliceEventHandler = func(cache.SharedIndexInformer, cache.ResourceEventHandler) error {
		return err
	}

	return func() {
		addEndpointSliceEventHandler = oldAddHandler
	}
}
