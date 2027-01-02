// Command utgard prepares configuration for the Utgard library.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/bpradana/utgard/internal/learn"
)

// Each RESPONSE is one saved response. Useful samples are a list, a record, and the 401, 403, 404, 405 and 429 errors.
var errUsage = errors.New(`usage: utgard learn RESPONSE... > profile.json (save each RESPONSE with "curl -i")`)

func main() {
	notes := log.New(os.Stderr, "", 0)

	err := run(os.Args[1:], os.Stdout, notes)
	if err != nil {
		notes.Fatal(err)
	}
}

func run(args []string, output io.Writer, notes *log.Logger) error {
	if len(args) < 2 || args[0] != "learn" {
		return errUsage
	}

	samples, err := readSamples(args[1:])
	if err != nil {
		return err
	}

	profile, remarks, err := learn.Profile(samples)
	if err != nil {
		return fmt.Errorf("learn profile: %w", err)
	}

	for _, remark := range remarks {
		notes.Println(remark)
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
