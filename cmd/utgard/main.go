// Command utgard prepares configuration for the Utgard library.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/spf13/cobra"

	"github.com/bpradana/utgard/internal/learn"
)

func main() {
	err := newRoot().Execute()
	if err != nil {
		os.Exit(1)
	}
}

func newRoot() *cobra.Command {
	var strict bool

	root := &cobra.Command{
		Use: "utgard", Short: "Prepare configuration for the Utgard library", Version: version(), SilenceUsage: true,
	}
	learnCommand := &cobra.Command{
		Use:   "learn RESPONSE...",
		Short: "Print a host profile that matches saved responses",
		Long: "Print a host profile that matches saved responses. Save each one with \"curl -i\". Useful samples are a " +
			"list, a\nrecord, and the 401, 403, 404, 405 and 429 errors. The profile keeps names and types, not values. " +
			"Check the\nnames too, because a name can be data.",
		Example: "  utgard learn list.http record.http missing.http > profile.json",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(command *cobra.Command, paths []string) error {
			return writeProfile(paths, strict, command.OutOrStdout(), command.ErrOrStderr())
		},
	}
	learnCommand.Flags().BoolVar(&strict, "strict", false, "leave out every name that is not common in errors and lists")
	root.AddCommand(learnCommand)

	return root
}

// release is the version of a packaged build. The release workflow sets it.
//
//nolint:gochecknoglobals // The linker can only set a package variable.
var release string

// version is the release, the module version of an installed build, or the commit of a local one.
func version() string {
	if release != "" {
		return release
	}

	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}

	return info.Main.Version
}

// writeProfile writes the profile to output, and what it could not keep to notes.
func writeProfile(paths []string, strict bool, output, notes io.Writer) error {
	samples, err := readSamples(paths)
	if err != nil {
		return err
	}

	profile, remarks, err := learn.Profile(samples, strict)
	if err != nil {
		return fmt.Errorf("learn profile: %w", err)
	}

	for _, remark := range remarks {
		_, err = fmt.Fprintln(notes, remark)
		if err != nil {
			return fmt.Errorf("write notes: %w", err)
		}
	}

	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")

	err = encoder.Encode(profile)
	if err != nil {
		return fmt.Errorf("write profile: %w", err)
	}

	return nil
}

func readSamples(paths []string) ([]learn.Sample, error) {
	samples := make([]learn.Sample, 0, len(paths))

	for _, path := range paths {
		data, err := os.ReadFile(path) //nolint:gosec // The user names the files to read.
		if err != nil {
			return nil, fmt.Errorf("read sample: %w", err)
		}

		sample, err := learn.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}

		samples = append(samples, sample)
	}

	return samples, nil
}
