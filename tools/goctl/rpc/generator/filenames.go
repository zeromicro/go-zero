package generator

import (
	"fmt"
	"path"
	"strings"

	"github.com/zeromicro/go-zero/tools/goctl/rpc/parser"
	"github.com/zeromicro/go-zero/tools/goctl/util/format"
)

type serviceInfo struct {
	Name       string       `json:"name"`
	ServerFile string       `json:"serverFile,omitempty"`
	ClientFile string       `json:"clientFile,omitempty"`
	Methods    []methodInfo `json:"methods"`
}

type methodInfo struct {
	Name            string `json:"name"`
	Line            int    `json:"line"`
	Request         string `json:"request"`
	Response        string `json:"response"`
	ClientStreaming bool   `json:"clientStreaming"`
	ServerStreaming bool   `json:"serverStreaming"`
	LogicFile       string `json:"logicFile,omitempty"`
}

// planFiles checks for collisions before generation and supplies the same paths to inspect.
func (g *Generator) planFiles(proto parser.Proto, c *ZRpcContext) ([]serviceInfo, error) {
	owners := make(map[string]string)
	file := func(dir, name, owner string) (string, error) {
		base, err := format.FileNamingFormat(g.cfg.NamingFormat, name)
		if err != nil {
			return "", err
		}
		filename := path.Join(dir, base+".go")
		if prev, ok := owners[filename]; ok {
			return "", fmt.Errorf("%q and %q generate the same file %q", prev, owner, filename)
		}
		owners[filename] = owner
		return filename, nil
	}
	clientDir, err := clientDirectory(proto, g.cfg.NamingFormat, c.Multiple)
	if err != nil {
		return nil, err
	}
	services := make([]serviceInfo, 0, len(proto.Service))
	for _, service := range proto.Service {
		var group string
		if c.Multiple {
			group = strings.ToLower(service.Name)
		}
		info := serviceInfo{Name: service.Name, Methods: make([]methodInfo, 0, len(service.RPC))}
		if !c.ClientOnly {
			info.ServerFile, err = file(path.Join("internal/server", group), service.Name+"_server", service.Name)
			if err != nil {
				return nil, err
			}
		}
		if c.IsGenClient {
			info.ClientFile, err = file(path.Join(clientDir, group), service.Name, service.Name)
			if err != nil {
				return nil, err
			}
		}
		for _, rpc := range service.RPC {
			method := methodInfo{
				Name:            rpc.Name,
				Line:            rpc.Position.Line,
				Request:         rpc.RequestType,
				Response:        rpc.ReturnsType,
				ClientStreaming: rpc.StreamsRequest,
				ServerStreaming: rpc.StreamsReturns,
			}
			if !c.ClientOnly {
				method.LogicFile, err = file(path.Join("internal/logic", group), rpc.Name+"_logic", service.Name+"."+rpc.Name)
				if err != nil {
					return nil, err
				}
			}
			info.Methods = append(info.Methods, method)
		}
		services = append(services, info)
	}
	return services, nil
}
