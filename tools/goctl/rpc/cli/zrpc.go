package cli

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/zeromicro/go-zero/tools/goctl/internal/genreport"
	"github.com/zeromicro/go-zero/tools/goctl/rpc/generator"
)

var (
	errInvalidGrpcOutput = errors.New("ZRPC: missing --go-grpc_out")
	errInvalidGoOutput   = errors.New("ZRPC: missing --go_out")
	errInvalidZrpcOutput = errors.New("ZRPC: missing zrpc output, please use --zrpc_out to specify the output")
)

// ZRPC generates grpc code directly by protoc and generates
// zrpc code by goctl.
func ZRPC(cmd *cobra.Command, args []string) error {
	if cmd != nil {
		if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
			report := genreport.New()
			err := generateRPC(args, report)
			return report.Finish(cmd, err)
		}
	}
	return generateRPC(args, nil)
}

func generateRPC(args []string, report *genreport.Report) error {
	if VarBoolClientOnly && !VarBoolClient {
		return errors.New("--client-only cannot be combined with --client=false")
	}

	protocArgs := wrapProtocCmd("protoc", args)
	source := args[0]
	grpcOutList := VarStringSliceGoGRPCOut
	goOutList := VarStringSliceGoOut
	zrpcOut := VarStringZRPCOut
	style := VarStringStyle
	verbose := VarBoolVerbose
	if len(grpcOutList) == 0 {
		return errInvalidGrpcOutput
	}
	if len(goOutList) == 0 {
		return errInvalidGoOutput
	}
	goOut := goOutList[len(goOutList)-1]
	grpcOut := grpcOutList[len(grpcOutList)-1]
	if len(goOut) == 0 {
		return errInvalidGrpcOutput
	}
	if len(zrpcOut) == 0 {
		return errInvalidZrpcOutput
	}
	isGooglePlugin := len(grpcOut) > 0
	goOut, err := filepath.Abs(goOut)
	if err != nil {
		return err
	}
	grpcOut, err = filepath.Abs(grpcOut)
	if err != nil {
		return err
	}
	zrpcOut, err = filepath.Abs(zrpcOut)
	if err != nil {
		return err
	}

	var ctx generator.ZRpcContext
	ctx.Multiple = VarBoolMultiple
	ctx.Src = source
	ctx.GoOutput = goOut
	ctx.GrpcOutput = grpcOut
	ctx.IsGooglePlugin = isGooglePlugin
	ctx.Output = zrpcOut
	ctx.ProtocCmd = strings.Join(protocArgs, " ")
	ctx.IsGenClient = VarBoolClient
	ctx.ClientOnly = VarBoolClientOnly
	ctx.Module = VarStringModule
	ctx.NameFromFilename = VarBoolNameFromFilename
	ctx.ProtoPaths = VarStringSliceProtoPath
	ctx.TemplateHome = VarStringHome
	ctx.TemplateRemote = VarStringRemote
	ctx.TemplateBranch = VarStringBranch
	var onSave func(string, bool, bool)
	if report != nil {
		onSave = func(path string, existed, written bool) {
			name, err := filepath.Rel(zrpcOut, path)
			if err != nil {
				name = path
			}
			name = filepath.ToSlash(name)
			switch {
			case !written:
				report.Preserved = append(report.Preserved, name)
			case existed:
				report.Regenerated = append(report.Regenerated, name)
			default:
				report.Created = append(report.Created, name)
			}
		}
	}
	g, err := generator.NewGeneratorWithReport(style, verbose, onSave)
	if err != nil {
		return err
	}
	return g.Generate(&ctx)
}

func wrapProtocCmd(name string, args []string) []string {
	ret := append([]string{name}, args...)
	for _, protoPath := range VarStringSliceProtoPath {
		ret = append(ret, "--proto_path", protoPath)
	}
	for _, goOpt := range VarStringSliceGoOpt {
		ret = append(ret, "--go_opt", goOpt)
	}
	for _, goGRPCOpt := range VarStringSliceGoGRPCOpt {
		ret = append(ret, "--go-grpc_opt", goGRPCOpt)
	}
	for _, goOut := range VarStringSliceGoOut {
		ret = append(ret, "--go_out", goOut)
	}
	for _, goGRPCOut := range VarStringSliceGoGRPCOut {
		ret = append(ret, "--go-grpc_out", goGRPCOut)
	}
	for _, plugin := range VarStringSlicePlugin {
		ret = append(ret, "--plugin="+plugin)
	}
	return ret
}
