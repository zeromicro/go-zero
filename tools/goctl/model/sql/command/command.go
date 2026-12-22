package command

import (
	"errors"
	"io"
	"path/filepath"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/spf13/cobra"
	"github.com/zeromicro/go-zero/core/collection"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/postgres"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/tools/goctl/config"
	"github.com/zeromicro/go-zero/tools/goctl/internal/genreport"
	"github.com/zeromicro/go-zero/tools/goctl/model/internal/templates"
	"github.com/zeromicro/go-zero/tools/goctl/model/sql/command/migrationnotes"
	"github.com/zeromicro/go-zero/tools/goctl/model/sql/gen"
	"github.com/zeromicro/go-zero/tools/goctl/model/sql/model"
	"github.com/zeromicro/go-zero/tools/goctl/model/sql/util"
	"github.com/zeromicro/go-zero/tools/goctl/util/console"
)

var (
	// VarStringSrc describes the source file of sql.
	VarStringSrc string
	// VarStringDir describes the output directory of sql.
	VarStringDir string
	// VarBoolCache describes whether the cache is enabled.
	VarBoolCache bool
	// VarBoolIdea describes whether is idea or not.
	VarBoolIdea bool
	// VarStringURL describes the dsn of the sql.
	VarStringURL string
	// VarStringSliceTable describes tables.
	VarStringSliceTable []string
	// VarStringStyle describes the style.
	VarStringStyle string
	// VarStringDatabase describes the database.
	VarStringDatabase string
	// VarStringSchema describes the schema of postgresql.
	VarStringSchema string
	// VarStringHome describes the goctl home.
	VarStringHome string
	// VarStringRemote describes the remote git repository.
	VarStringRemote string
	// VarStringBranch describes the git branch of the repository.
	VarStringBranch string
	// VarBoolStrict describes whether the strict mode is enabled.
	VarBoolStrict bool
	// VarStringSliceIgnoreColumns represents the columns which are ignored.
	VarStringSliceIgnoreColumns []string
	// VarStringCachePrefix describes the prefix of cache.
	VarStringCachePrefix string
)

var errNotMatched = errors.New("sql not matched")

// MysqlDDL generates model code from ddl
func MysqlDDL(cmd *cobra.Command, _ []string) error {
	if cmd != nil {
		if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
			report := genreport.New()
			err := generateDDL(report, cmd.ErrOrStderr())
			return report.Finish(cmd, err)
		}
	}
	return generateDDL(nil, nil)
}

func generateDDL(report *genreport.Report, warnings io.Writer) error {
	if report == nil {
		migrationnotes.BeforeCommands(VarStringDir, VarStringStyle)
	}
	if VarBoolCache && len(VarStringCachePrefix) == 0 {
		return errors.New("cache prefix is empty")
	}
	src := VarStringSrc
	dir := VarStringDir
	cache := VarBoolCache
	idea := VarBoolIdea
	style := VarStringStyle
	database := VarStringDatabase
	if err := templates.Prepare(VarStringHome, VarStringRemote, VarStringBranch); err != nil {
		return err
	}
	cfg, err := config.NewConfig(style)
	if err != nil {
		return err
	}

	arg := ddlArg{
		report:        report,
		warnings:      warnings,
		src:           src,
		dir:           dir,
		cfg:           cfg,
		cache:         cache,
		idea:          idea,
		database:      database,
		strict:        VarBoolStrict,
		ignoreColumns: mergeColumns(VarStringSliceIgnoreColumns),
		prefix:        VarStringCachePrefix,
	}
	return fromDDL(arg)
}

// MySqlDataSource generates model code from datasource
func MySqlDataSource(_ *cobra.Command, _ []string) error {
	migrationnotes.BeforeCommands(VarStringDir, VarStringStyle)
	if VarBoolCache && len(VarStringCachePrefix) == 0 {
		return errors.New("cache prefix is empty")
	}
	url := strings.TrimSpace(VarStringURL)
	dir := strings.TrimSpace(VarStringDir)
	cache := VarBoolCache
	idea := VarBoolIdea
	style := VarStringStyle
	if err := templates.Prepare(VarStringHome, VarStringRemote, VarStringBranch); err != nil {
		return err
	}

	tableValue := VarStringSliceTable
	patterns := parseTableList(tableValue)
	cfg, err := config.NewConfig(style)
	if err != nil {
		return err
	}

	arg := dataSourceArg{
		url:           url,
		dir:           dir,
		tablePat:      patterns,
		cfg:           cfg,
		cache:         cache,
		idea:          idea,
		strict:        VarBoolStrict,
		ignoreColumns: mergeColumns(VarStringSliceIgnoreColumns),
		prefix:        VarStringCachePrefix,
	}
	return fromMysqlDataSource(arg)
}

func mergeColumns(columns []string) []string {
	set := collection.NewSet[string]()
	for _, v := range columns {
		fields := strings.FieldsFunc(v, func(r rune) bool {
			return r == ','
		})
		set.Add(fields...)
	}
	return set.Keys()
}

type pattern map[string]struct{}

func (p pattern) Match(s string) bool {
	for v := range p {
		match, err := filepath.Match(v, s)
		if err != nil {
			console.Error("%+v", err)
			continue
		}
		if match {
			return true
		}
	}
	return false
}

func (p pattern) list() []string {
	ret := make([]string, 0, len(p))
	for v := range p {
		ret = append(ret, v)
	}
	return ret
}

func parseTableList(tableValue []string) pattern {
	tablePattern := make(pattern)
	for _, v := range tableValue {
		fields := strings.FieldsFunc(v, func(r rune) bool {
			return r == ','
		})
		for _, f := range fields {
			tablePattern[f] = struct{}{}
		}
	}
	return tablePattern
}

// PostgreSqlDataSource generates model code from datasource
func PostgreSqlDataSource(_ *cobra.Command, _ []string) error {
	migrationnotes.BeforeCommands(VarStringDir, VarStringStyle)
	url := strings.TrimSpace(VarStringURL)
	dir := strings.TrimSpace(VarStringDir)
	cache := VarBoolCache
	idea := VarBoolIdea
	style := VarStringStyle
	schema := VarStringSchema
	if err := templates.Prepare(VarStringHome, VarStringRemote, VarStringBranch); err != nil {
		return err
	}

	if len(schema) == 0 {
		schema = "public"
	}

	patterns := parseTableList(VarStringSliceTable)
	cfg, err := config.NewConfig(style)
	if err != nil {
		return err
	}
	ignoreColumns := mergeColumns(VarStringSliceIgnoreColumns)

	arg := pgDataSourceArg{
		url:           url,
		dir:           dir,
		tablePat:      patterns,
		schema:        schema,
		cfg:           cfg,
		cache:         cache,
		idea:          idea,
		strict:        VarBoolStrict,
		ignoreColumns: ignoreColumns,
		prefix:        VarStringCachePrefix,
	}

	return fromPostgreSqlDataSource(arg)
}

type ddlArg struct {
	report        *genreport.Report
	warnings      io.Writer
	src, dir      string
	cfg           *config.Config
	cache, idea   bool
	database      string
	strict        bool
	ignoreColumns []string
	prefix        string
}

func fromDDL(arg ddlArg) error {
	log := console.NewConsole(arg.idea)
	src := strings.TrimSpace(arg.src)
	if len(src) == 0 {
		return errors.New("expected path or path globbing patterns, but nothing found")
	}

	files, err := util.MatchFiles(src)
	if err != nil {
		return err
	}

	if len(files) == 0 {
		return errNotMatched
	}

	opts := []gen.Option{gen.WithConsoleOption(log), gen.WithIgnoreColumns(arg.ignoreColumns)}
	if arg.report != nil {
		opts = append(opts, gen.WithDDLReport(func(path string, existed, written bool) {
			arg.report.Record(filepath.Base(path), existed, written)
		}, arg.warnings))
	}
	generator, err := gen.NewDefaultGenerator(arg.prefix, arg.dir, arg.cfg, opts...)
	if err != nil {
		return err
	}

	return generator.StartFromDDLFiles(files, arg.cache, arg.strict, arg.database)
}

type dataSourceArg struct {
	url, dir      string
	tablePat      pattern
	cfg           *config.Config
	cache, idea   bool
	strict        bool
	ignoreColumns []string
	prefix        string
}

func fromMysqlDataSource(arg dataSourceArg) error {
	log := console.NewConsole(arg.idea)
	if len(arg.url) == 0 {
		return errors.New("expected data source of mysql, but nothing found")
	}

	if len(arg.tablePat) == 0 {
		return errors.New("expected table or table globbing patterns, but nothing found")
	}

	dsn, err := mysql.ParseDSN(arg.url)
	if err != nil {
		return err
	}

	logx.Disable()
	databaseSource := strings.TrimSuffix(arg.url, "/"+dsn.DBName) + "/information_schema"
	db := sqlx.NewMysql(databaseSource)
	im := model.NewInformationSchemaModel(db)

	tables, err := im.GetAllTables(dsn.DBName)
	if err != nil {
		return err
	}

	matchTables := make(map[string]*model.Table)
	for _, item := range tables {
		if !arg.tablePat.Match(item) {
			continue
		}

		columnData, err := im.FindColumns(dsn.DBName, item)
		if err != nil {
			return err
		}

		table, err := columnData.Convert()
		if err != nil {
			return err
		}

		matchTables[item] = table
	}

	if len(matchTables) == 0 {
		return errors.New("no tables matched")
	}

	generator, err := gen.NewDefaultGenerator(arg.prefix, arg.dir, arg.cfg,
		gen.WithConsoleOption(log), gen.WithIgnoreColumns(arg.ignoreColumns))
	if err != nil {
		return err
	}

	return generator.StartFromInformationSchema(matchTables, arg.cache, arg.strict)
}

type pgDataSourceArg struct {
	url, dir      string
	tablePat      pattern
	schema        string
	cfg           *config.Config
	cache, idea   bool
	strict        bool
	ignoreColumns []string
	prefix        string
}

func fromPostgreSqlDataSource(arg pgDataSourceArg) error {
	log := console.NewConsole(arg.idea)
	if len(arg.url) == 0 {
		return errors.New("expected data source of postgresql, but nothing found")
	}

	if len(arg.tablePat) == 0 {
		return errors.New("expected table or table globbing patterns, but nothing found")
	}
	db := postgres.New(arg.url)
	im := model.NewPostgreSqlModel(db)

	tables, err := im.GetAllTables(arg.schema)
	if err != nil {
		return err
	}

	matchTables := make(map[string]*model.Table)
	for _, item := range tables {
		if !arg.tablePat.Match(item) {
			continue
		}

		columnData, err := im.FindColumns(arg.schema, item)
		if err != nil {
			return err
		}

		table, err := columnData.Convert()
		if err != nil {
			return err
		}

		matchTables[item] = table
	}

	if len(matchTables) == 0 {
		return errors.New("no tables matched")
	}

	generator, err := gen.NewDefaultGenerator(arg.prefix, arg.dir, arg.cfg, gen.WithConsoleOption(log),
		gen.WithPostgreSql(), gen.WithIgnoreColumns(arg.ignoreColumns))
	if err != nil {
		return err
	}

	return generator.StartFromInformationSchema(matchTables, arg.cache, arg.strict)
}
