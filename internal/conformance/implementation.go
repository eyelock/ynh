package conformance

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Implementation says what each role runs.
type Implementation struct {
	Name  string                  `yaml:"name"`
	Env   map[string]string       `yaml:"env"`
	Roles map[string][]CommandArg `yaml:"roles"`
	// AllowList says how a case's allow-list of repositories is configured.
	AllowList *AllowList `yaml:"allow_list"`
}

// AllowList is the file that configures which repositories an install may
// fetch from. In Content, {allow} is a JSON array of their directories.
type AllowList struct {
	File    string `yaml:"file"`
	Content string `yaml:"content"`
}

// CommandArg is one argument of a role's command: a word, or an optional group
// of words that is left out when the case gives no value for one of its
// placeholders.
type CommandArg struct {
	Words    []string
	Optional bool
}

// UnmarshalYAML reads a string as a word and a list as an optional group.
func (a *CommandArg) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.SequenceNode {
		a.Optional = true
		return n.Decode(&a.Words)
	}
	var s string
	if err := n.Decode(&s); err != nil {
		return err
	}
	a.Words = []string{s}
	return nil
}

// builtin is ynh's own implementation file.
const builtin = `
name: ynh
env: { YNH_HOME: "{home}/.ynh" }
roles:
  validator: [ynd, validate, "{path}"]
  installer: [ynh, install, "{path}", --trust]
  launcher: [ynh, run, "local/{harness}", ["-v", "{vendor}"]]
  builder: [ynd, marketplace, build, ["-v", "{vendor}"]]
  cli: [ynh]
  registrar: [ynh, registry, add, "{url}"]
  searcher: [ynh, search, "{query}", --format, json]
  source-adder: [ynh, sources, add, "{path}"]
  name-installer: [ynh, install, "{name}", ["--ref", "{ref}"]]
  lister: [ynh, ls, --format, json]
allow_list:
  file: "{home}/.ynh/config.json"
  content: '{"allowed_remote_sources": {allow}}'
`

// Builtin returns ynh's implementation, running the ynd at yndPath and the ynh
// beside it, else the ynh on PATH.
func Builtin(yndPath string) (Implementation, error) {
	var impl Implementation
	if err := decodeYAML([]byte(builtin), "conformance-implementation", &impl); err != nil {
		return impl, fmt.Errorf("built-in implementation: %w", err)
	}
	ynh := filepath.Join(filepath.Dir(yndPath), "ynh")
	if _, err := os.Stat(ynh); err != nil {
		ynh = "ynh"
	}
	for _, command := range impl.Roles {
		switch command[0].Words[0] {
		case "ynd":
			command[0].Words = []string{yndPath}
		case "ynh":
			command[0].Words = []string{ynh}
		}
	}
	return impl, nil
}

// LoadImplementation reads an implementation file. A command path that holds a
// separator is relative to the file's folder.
func LoadImplementation(file string) (Implementation, error) {
	var impl Implementation
	data, err := os.ReadFile(file)
	if err != nil {
		return impl, err
	}
	if err := decodeYAML(data, "conformance-implementation", &impl); err != nil {
		return impl, fmt.Errorf("implementation %s: %w", file, err)
	}
	dir, err := filepath.Abs(filepath.Dir(file))
	if err != nil {
		return impl, err
	}
	for _, command := range impl.Roles {
		first := command[0].Words[0]
		if strings.ContainsRune(first, '/') && !filepath.IsAbs(first) {
			command[0].Words = []string{filepath.Join(dir, first)}
		}
	}
	return impl, nil
}

// resolve replaces each role's program with its full path, so a run fails at
// once when one is missing rather than in every case.
func (impl Implementation) resolve(roles []string) error {
	for _, role := range roles {
		command, ok := impl.Roles[role]
		if !ok {
			continue
		}
		full, err := exec.LookPath(command[0].Words[0])
		if err != nil {
			return fmt.Errorf("role %s: %w", role, err)
		}
		if full, err = filepath.Abs(full); err != nil {
			return err
		}
		command[0].Words = []string{full}
	}
	return nil
}

var withRe = regexp.MustCompile(`\{(path|harness|vendor|url|name|ref|query)\}`)

// argv builds a role's command line for one call. expand fills the case's own
// placeholders.
func (impl Implementation) argv(call Call, expand func(string) (string, error)) ([]string, error) {
	var argv []string
	for _, arg := range impl.Roles[call.Role] {
		words := make([]string, 0, len(arg.Words))
		missing := ""
		for _, word := range arg.Words {
			word = withRe.ReplaceAllStringFunc(word, func(m string) string {
				v, ok := call.With[strings.Trim(m, "{}")]
				if !ok {
					missing = m
					return m
				}
				return v
			})
			words = append(words, word)
		}
		if missing != "" {
			if arg.Optional {
				continue
			}
			return nil, fmt.Errorf("role %s needs %s, which the case does not give", call.Role, missing)
		}
		argv = append(argv, words...)
	}
	argv = append(argv, call.Args...)
	for i := range argv {
		var err error
		if argv[i], err = expand(argv[i]); err != nil {
			return nil, err
		}
	}
	return argv, nil
}
