package adaptertest_test

import (
	"testing"

	"github.com/bpradana/utgard/internal/adaptertest"
)

func TestReference(t *testing.T) {
	t.Parallel()
	adaptertest.Run(t, adaptertest.Reference)
}
