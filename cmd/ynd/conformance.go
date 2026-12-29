package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/eyelock/ynh/docs/spec"
	"github.com/eyelock/ynh/internal/conformance"
)

// errCannotRun means a conformance run could not be made: exit 2, so that it
// is never read as a failed statement (exit 1).
var errCannotRun = errors.New("conformance could not run")

// cannotRunError carries why, in the shape --format asked for, while matching
// errCannotRun.
type cannotRunError struct{ err error }

func (e cannotRunError) Error() string        { return e.err.Error() }
func (e cannotRunError) Unwrap() error        { return e.err }
func (e cannotRunError) Is(target error) bool { return target == errCannotRun }

// errConformanceFailed means the run was made and a statement failed. The
// report is the message, so main adds none.
var errConformanceFailed = errors.New("conformance failed")

func cmdConformance(args []string) error {
	return cmdConformanceTo(args, os.Stdout, os.Stderr)
}

func cmdConformanceTo(args []string, stdout, stderr io.Writer) error {
	structured := detectJSONFormat(args)
	cannot := func(code string, err error) error {
		return cannotRunError{cliError(stderr, structured, code, err.Error())}
	}

	opts := conformance.Options{Docs: spec.FS}
	var format, implFile, vectorDir string
	format = "text"
	for i := 0; i < len(args); i++ {
		var target *string
		switch args[i] {
		case "--format":
			target = &format
		case "--implementation":
			target = &implFile
		case "--vectors":
			target = &vectorDir
		case "--id":
			target = &opts.ID
		case "-h", "--help":
			return errHelp
		default:
			if strings.HasPrefix(args[i], "-") {
				return cannot(errCodeInvalidInput, fmt.Errorf("unknown flag: %s", args[i]))
			}
			opts.Specs = append(opts.Specs, args[i])
			continue
		}
		if i+1 >= len(args) {
			return cannot(errCodeInvalidInput, fmt.Errorf("%s requires a value", args[i]))
		}
		i++
		*target = args[i]
	}
	if format != "text" && format != "json" {
		return cannot(errCodeInvalidInput, fmt.Errorf("invalid --format value %q (want text or json)", format))
	}

	var err error
	if vectorDir != "" {
		if _, err := os.Stat(vectorDir); err != nil {
			return cannot(errCodeNotFound, err)
		}
		opts.Vectors = os.DirFS(vectorDir)
	} else if opts.Vectors, err = fs.Sub(spec.FS, "vectors"); err != nil {
		return cannot(errCodeIOError, err)
	}
	if implFile != "" {
		opts.Implementation, err = conformance.LoadImplementation(implFile)
	} else {
		var self string
		if self, err = os.Executable(); err == nil {
			opts.Implementation, err = conformance.Builtin(self)
		}
	}
	if err != nil {
		return cannot(errCodeConfigError, err)
	}

	report, err := conformance.Run(opts)
	if err != nil {
		return cannot(errCodeConfigError, err)
	}
	if format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		err = enc.Encode(report)
	} else {
		err = printConformanceText(stdout, report)
	}
	if err != nil {
		return cannot(errCodeIOError, err)
	}
	if report.Summary.Fail > 0 {
		return errConformanceFailed
	}
	return nil
}

func printConformanceText(w io.Writer, r conformance.Report) error {
	if _, err := fmt.Fprintf(w, "Implementation: %s\n", r.Implementation); err != nil {
		return err
	}
	for _, s := range r.Specs {
		if _, err := fmt.Fprintf(w, "\n%s\n", s.Spec); err != nil {
			return err
		}
		tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		for _, st := range s.Statements {
			names := make([]string, 0, len(st.Vectors))
			for _, v := range st.Vectors {
				_, id, _ := strings.Cut(v.Name, "/")
				names = append(names, id)
			}
			if _, err := fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\n", st.ID, st.Status, strings.Join(names, ", "), st.Reason); err != nil {
				return err
			}
		}
		if err := tw.Flush(); err != nil {
			return err
		}
		if err := printConformanceFailures(w, s); err != nil {
			return err
		}
	}
	n := r.Summary
	_, err := fmt.Fprintf(w, "\n%d pass, %d fail, %d open, %d untested, %d untestable, %d elsewhere\n",
		n.Pass, n.Fail, n.Open, n.Untested, n.Untestable, n.Elsewhere)
	return err
}

// printConformanceFailures says what each failed or open case found, once per
// vector however many statements it covers.
func printConformanceFailures(w io.Writer, s conformance.SpecResult) error {
	seen := map[string]bool{}
	for _, st := range s.Statements {
		for _, v := range st.Vectors {
			if seen[v.Name] {
				continue
			}
			seen[v.Name] = true
			for _, c := range v.Cases {
				for _, f := range c.Failures {
					if _, err := fmt.Fprintf(w, "  %s %s, %q: %s\n", c.Status, v.Name, c.Name, f); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
