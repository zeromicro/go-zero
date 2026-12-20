package generator

import (
	"encoding/json"
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"
	conf "github.com/zeromicro/go-zero/tools/goctl/config"
)

type inspection struct {
	Source   string        `json:"source"`
	Services []serviceInfo `json:"services"`
}

// InspectCommand lists RPC methods and expected files without running protoc.
func InspectCommand(cmd *cobra.Command, args []string) error {
	flags := cmd.Flags()
	style, _ := flags.GetString("style")
	asJSON, _ := flags.GetBool("json")
	c := &ZRpcContext{Src: args[0]}
	c.Multiple, _ = flags.GetBool("multiple")
	c.IsGenClient, _ = flags.GetBool("client")
	c.ClientOnly, _ = flags.GetBool("client-only")
	c.ProtoPaths, _ = flags.GetStringSlice("proto_path")
	report, err := inspectRPC(c, style)
	out := cmd.OutOrStdout()
	if asJSON {
		if err == nil {
			return json.NewEncoder(out).Encode(report)
		}
		cmd.SilenceUsage = true
		if writeErr := json.NewEncoder(out).Encode(map[string]string{"error": err.Error()}); writeErr != nil {
			return writeErr
		}
		cmd.SilenceErrors = true
		return err
	}
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "SERVICE\tMETHOD\tLOGIC FILE\tSERVER FILE\tCLIENT FILE")
	for _, s := range report.Services {
		for _, m := range s.Methods {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", s.Name, m.Name, m.LogicFile, s.ServerFile, s.ClientFile)
		}
	}
	return w.Flush()
}

func inspectRPC(c *ZRpcContext, style string) (*inspection, error) {
	cfg, err := conf.NewConfig(style)
	if err != nil {
		return nil, err
	}
	proto, err := loadProto(c)
	if err != nil {
		return nil, err
	}
	g := Generator{cfg: cfg}
	services, err := g.planFiles(proto, c)
	if err != nil {
		return nil, err
	}
	return &inspection{Source: proto.Src, Services: services}, nil
}
