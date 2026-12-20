package generator

import (
	"fmt"
	"path"
	"strings"

	"github.com/zeromicro/go-zero/tools/goctl/rpc/parser"
	"github.com/zeromicro/go-zero/tools/goctl/util/format"
)

// Check the paths selected by the generation mode before creating any files.
func (g *Generator) checkFilenames(proto parser.Proto, c *ZRpcContext) error {
	owners := make(map[string]string)
	check := func(dir, name, owner string) error {
		base, err := format.FileNamingFormat(g.cfg.NamingFormat, name)
		if err != nil {
			return err
		}
		file := path.Join(dir, base+".go")
		if prev, ok := owners[file]; ok {
			return fmt.Errorf("%q and %q generate the same file %q", prev, owner, file)
		}
		owners[file] = owner
		return nil
	}

	for _, service := range proto.Service {
		var group string
		if c.Multiple {
			group = strings.ToLower(service.Name)
			if !c.ClientOnly {
				if err := check(path.Join("internal/server", group), service.Name+"_server", service.Name); err != nil {
					return err
				}
			}
			if c.IsGenClient {
				if err := check(path.Join("client", group), service.Name, service.Name); err != nil {
					return err
				}
			}
		}
		if c.ClientOnly {
			continue
		}
		dir := path.Join("internal/logic", group)
		for _, rpc := range service.RPC {
			if err := check(dir, rpc.Name+"_logic", service.Name+"."+rpc.Name); err != nil {
				return err
			}
		}
	}
	return nil
}
