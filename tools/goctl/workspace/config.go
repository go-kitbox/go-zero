package workspace

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v2"
)

// ConfigFileName is the name of the config file goctl workspace reads.
const ConfigFileName = "goctl.yaml"

type (
	// Config is the goctl.yaml file.
	// Only the generate section is interpreted by goctl workspace, the other
	// top-level keys are collected in Others because they belong to other
	// commands, for example model.types_map.
	Config struct {
		Generate *Generate      `yaml:"generate"`
		Others   map[string]any `yaml:",inline"`
	}

	// Generate describes everything goctl workspace generates.
	Generate struct {
		// Output is the root directory of all the output directories.
		Output string `yaml:"output"`
		// Style is the naming format of the generated files.
		Style string `yaml:"style"`
		// DirTpl is the directory of the custom templates, the same as the -home flag.
		DirTpl string      `yaml:"dir_tpl"`
		API    []APIGroup  `yaml:"api"`
		RPC    []RPCGroup  `yaml:"rpc"`
		Model  []GormModel `yaml:"model"`
	}

	// APIGroup is a set of api services sharing one package name.
	APIGroup struct {
		Name   string     `yaml:"name"`
		Module string     `yaml:"module"`
		DirAPI string     `yaml:"dir_api"`
		APIs   []APIEntry `yaml:"apis"`
	}

	// APIEntry is one api file and everything derived from it.
	APIEntry struct {
		IDL    string `yaml:"idl"`
		Dir    string `yaml:"dir"`
		Module string `yaml:"module"`
		Style  string `yaml:"style"`
		Test   bool   `yaml:"test"`

		TypeGroup       bool   `yaml:"type_group"`
		SwaggerDir      string `yaml:"swagger_dir"`
		SwaggerFilename string `yaml:"swagger_filename"`
		SwaggerYAML     bool   `yaml:"swagger_yaml"`

		DartDir      string `yaml:"dart_dir"`
		DartHostname string `yaml:"dart_hostname"`
		DartScheme   string `yaml:"dart_scheme"`
		DartLegacy   bool   `yaml:"dart_legacy"`

		TSDir    string `yaml:"ts_dir"`
		TSCaller string `yaml:"ts_caller"`
		TSUnwrap bool   `yaml:"ts_unwrap"`

		JSDir    string `yaml:"js_dir"`
		JSCaller string `yaml:"js_caller"`
		JSUnwrap bool   `yaml:"js_unwrap"`
	}

	// RPCGroup is a set of rpc services sharing the directories of their
	// server skeletons and of their pb and client code.
	RPCGroup struct {
		Name      string       `yaml:"name"`
		Module    string       `yaml:"module"`
		DirRPC    string       `yaml:"dir_rpc"`
		ModuleLib string       `yaml:"module_lib"`
		DirLib    string       `yaml:"dir_lib"`
		Protos    []ProtoEntry `yaml:"protos"`
	}

	// ProtoEntry is one proto file and everything generated from it.
	ProtoEntry struct {
		IDL       string `yaml:"idl"`
		Dir       string `yaml:"dir"`
		Module    string `yaml:"module"`
		ModuleLib string `yaml:"module_lib"`

		ProtoPath []string `yaml:"proto_path"`
		Multiple  bool     `yaml:"multiple"`
		// Client says whether the client wrapper is generated, it defaults to true.
		Client     *bool  `yaml:"client"`
		ClientOnly bool   `yaml:"client_only"`
		Style      string `yaml:"style"`
	}

	// GormModel generates the GORM model and query code of the tables of a database.
	GormModel struct {
		Name     string `yaml:"name"`
		Module   string `yaml:"module"`
		Dir      string `yaml:"dir"`
		ModelPkg string `yaml:"model_pkg"`
		QueryPkg string `yaml:"query_pkg"`

		Source  *DataSource `yaml:"datasource"`
		Tables  PatternList `yaml:"tables"`
		Exclude PatternList `yaml:"exclude"`
		Prune   bool        `yaml:"prune"`
	}

	// DataSource describes how to connect to the database.
	// URL is a full connection string, when it is set the other fields are ignored.
	// URL and Password may refer to environment variables as ${VAR} or $VAR.
	DataSource struct {
		URL      string `yaml:"url"`
		Host     string `yaml:"host"`
		Port     string `yaml:"port"`
		User     string `yaml:"user"`
		Password string `yaml:"password"`
		DBName   string `yaml:"dbname"`
		SSLMode  string `yaml:"sslmode"`
		Schema   string `yaml:"schema"`
	}
)

// GenClient reports whether the client wrapper is generated, the default is true.
func (p ProtoEntry) GenClient() bool {
	return p.Client == nil || *p.Client
}

// PatternList is a list of regular expressions. Besides a list it also accepts
// a comma separated string, for example tables: 'user_.*, .*_log'.
type PatternList []string

// LoadConfig reads the goctl.yaml at path.
// Unknown keys inside generate are rejected, so that a typo is reported
// instead of being ignored.
func LoadConfig(path string) (*Config, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := yaml.UnmarshalStrict(content, &cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if cfg.Generate == nil {
		return nil, fmt.Errorf("%s: missing the generate section", path)
	}

	return &cfg, nil
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (p *PatternList) UnmarshalYAML(unmarshal func(any) error) error {
	var value any
	if err := unmarshal(&value); err != nil {
		return err
	}

	switch v := value.(type) {
	case nil:
		*p = nil
		return nil
	case string:
		*p = splitPatterns(v)
		return nil
	case []any:
		patterns := make(PatternList, 0, len(v))
		for _, item := range v {
			pattern, ok := item.(string)
			if !ok {
				return errors.New("expected a list of regular expressions or a comma separated string")
			}
			patterns = append(patterns, pattern)
		}
		*p = patterns
		return nil
	default:
		return errors.New("expected a list of regular expressions or a comma separated string")
	}
}

func splitPatterns(text string) []string {
	var patterns []string
	for p := range strings.SplitSeq(text, ",") {
		if p = strings.TrimSpace(p); p != "" {
			patterns = append(patterns, p)
		}
	}
	return patterns
}

var envRefRegexp = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// expandEnv replaces ${VAR} and $VAR with the values of the environment variables.
// A reference to a variable that is not set is an error, so that a password is
// never silently replaced by an empty string. A $ not followed by a variable
// name is kept as it is.
func expandEnv(value string) (string, error) {
	var (
		builder strings.Builder
		missing []string
		last    int
	)
	for _, m := range envRefRegexp.FindAllStringSubmatchIndex(value, -1) {
		builder.WriteString(value[last:m[0]])
		last = m[1]

		start, end := m[2], m[3]
		if start < 0 {
			start, end = m[4], m[5]
		}
		name := value[start:end]
		if v, ok := os.LookupEnv(name); ok {
			builder.WriteString(v)
		} else {
			missing = append(missing, name)
		}
	}
	builder.WriteString(value[last:])

	switch len(missing) {
	case 0:
		return builder.String(), nil
	case 1:
		return "", fmt.Errorf("the environment variable %s referenced by %q is not set", missing[0], value)
	default:
		return "", fmt.Errorf("the environment variables %s referenced by %q are not set",
			strings.Join(missing, ", "), value)
	}
}

// expand resolves the environment variables of the connection string and the password.
func (s DataSource) expand() (DataSource, error) {
	expanded := s

	var err error
	if expanded.URL, err = expandEnv(s.URL); err != nil {
		return DataSource{}, err
	}
	if expanded.Password, err = expandEnv(s.Password); err != nil {
		return DataSource{}, err
	}

	return expanded, nil
}
