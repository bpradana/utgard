package recordid_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/bpradana/utgard/internal/recordid"
)

const (
	maxIndex = 1<<56 - 1
	users    = "users"
	services = "services"
)

func TestVectors(t *testing.T) {
	t.Parallel()

	codec := newCodec(t, secret(0))

	for _, tc := range []struct {
		kind  string
		index uint64
		id    string
	}{
		{users, 0, "253b8de7-5728-42b4-8e43-bfe0b20ce4ed"},
		{users, 1, "e36168a2-fe72-4ec9-a57c-fd4546dd10bb"},
		{users, maxIndex, "bbb52bf0-03f0-450f-966d-3daef5eb984a"},
		{services, 0, "a315f7a7-0c5e-4c0d-96e9-6a4fe6446111"},
		{services, 1, "599b7358-34f6-45f3-bce2-aec4ee1b9ffd"},
	} {
		id, err := codec.Encode(tc.kind, tc.index)
		if err != nil || id != tc.id {
			t.Errorf("Encode(%q, %d) = %q, %v; want %q", tc.kind, tc.index, id, err, tc.id)
		}

		index, ok := codec.Decode(tc.kind, tc.id, maxIndex+1)
		if !ok || index != tc.index {
			t.Errorf("Decode(%q, %q) = %d, %v; want %d", tc.kind, tc.id, index, ok, tc.index)
		}
	}
}

func TestEncodeRejectsLargeIndex(t *testing.T) {
	t.Parallel()

	_, err := newCodec(t, secret(0)).Encode(users, maxIndex+1)
	if err == nil {
		t.Fatal("index 2^56 was accepted")
	}
}

func TestDecodeRejects(t *testing.T) {
	t.Parallel()

	codec := newCodec(t, secret(0))

	for name, id := range map[string]string{
		"empty":          "",
		"other kind":     "a315f7a7-0c5e-4c0d-96e9-6a4fe6446111",
		"changed digit":  "253b8de7-5728-42b4-8e43-bfe0b20ce4ee",
		"wrong version":  "253b8de7-5728-52b4-8e43-bfe0b20ce4ed",
		"wrong variant":  "253b8de7-5728-42b4-ce43-bfe0b20ce4ed",
		"moved hyphen":   "253b8de75-728-42b4-8e43-bfe0b20ce4ed",
		"not hex":        "253b8de7-5728-42b4-8e43-bfe0b20ce4eg",
		"no hyphens":     "253b8de7572842b48e43bfe0b20ce4ed",
		"trailing bytes": "253b8de7-5728-42b4-8e43-bfe0b20ce4ed0",
	} {
		index, ok := codec.Decode(users, id, maxIndex+1)
		if ok {
			t.Errorf("%s: %q decoded to %d", name, id, index)
		}
	}
}

func TestDecodeChecksTheCount(t *testing.T) {
	t.Parallel()

	index, ok := newCodec(t, secret(0)).Decode(users, "e36168a2-fe72-4ec9-a57c-fd4546dd10bb", 1)
	if ok {
		t.Fatalf("index %d was accepted with a count of 1", index)
	}
}

func TestShaped(t *testing.T) {
	t.Parallel()

	codec := newCodec(t, secret(0))

	for id, want := range map[string]bool{
		"253b8de7-5728-42b4-8e43-bfe0b20ce4ed":  true,
		"253B8DE7-5728-42B4-8E43-BFE0B20CE4ED":  true,
		"00000000-0000-0000-0000-000000000000":  true,
		"253b8de7-5728-42b4-8e43-bfe0b20ce4eg":  false,
		"253b8de75-728-42b4-8e43-bfe0b20ce4ed":  false,
		"253b8de7-5728-42b4-8e43-bfe0b20ce4ed0": false,
		"login":                                 false,
		"":                                      false,
	} {
		if got := codec.Shaped(id); got != want {
			t.Errorf("Shaped(%q) = %v", id, got)
		}
	}
}

func TestPreviousSecretsDecodeOnly(t *testing.T) {
	t.Parallel()

	old, err := newCodec(t, secret(1)).Encode(users, 7)
	if err != nil {
		t.Fatal(err)
	}

	rotated := newCodec(t, secret(0), secret(1))

	index, ok := rotated.Decode(users, old, 8)
	if !ok || index != 7 {
		t.Fatalf("old ID decoded to %d, %v", index, ok)
	}

	current, err := rotated.Encode(users, 7)
	if err != nil || current == old {
		t.Fatalf("new ID %q still uses the previous secret: %v", current, err)
	}

	_, ok = newCodec(t, secret(0)).Decode(users, old, 8)
	if ok {
		t.Fatal("ID from an unknown secret was accepted")
	}
}

func FuzzDecode(f *testing.F) {
	codec, err := recordid.New(recordid.Format{}, secret(0))
	if err != nil {
		f.Fatal(err)
	}

	f.Add("253b8de7-5728-42b4-8e43-bfe0b20ce4ed")
	f.Add("a315f7a7-0c5e-4c0d-96e9-6a4fe6446111")
	f.Add("")
	f.Fuzz(func(t *testing.T, id string) {
		index, ok := codec.Decode(users, id, maxIndex+1)
		if !ok {
			return
		}

		again, err := codec.Encode(users, index)
		if err != nil || !strings.EqualFold(again, id) {
			t.Fatalf("%q decoded to %d, which encodes to %q, %v", id, index, again, err)
		}
	})
}

func BenchmarkEncode(b *testing.B) {
	codec, err := recordid.New(recordid.Format{}, secret(0))
	if err != nil {
		b.Fatal(err)
	}

	var index uint64

	for b.Loop() {
		_, err = codec.Encode(users, index)
		if err != nil {
			b.Fatal(err)
		}

		index++
	}
}

func newCodec(t *testing.T, current []byte, previous ...[]byte) *recordid.Codec {
	t.Helper()

	codec, err := recordid.New(recordid.Format{}, current, previous...)
	if err != nil {
		t.Fatal(err)
	}

	return codec
}

// secret returns 32 ascending bytes. Start 0 is the secret of the published vectors.
func secret(start byte) []byte {
	key := make([]byte, 32)
	for i := range key {
		key[i] = start + byte(i)
	}

	return key
}

// A weak generator shows most of its seed in each UUID, and the rest follows from the seed. One ID is then enough to
// recognize the generator. The same method must find nothing in our IDs.
func TestSeedRecoveryFindsNothing(t *testing.T) {
	t.Parallel()

	const ids = 100_000

	for seed := range uint64(1000) {
		if weak := weakUUID(seed * 0x9e3779b97f4a7c15); !holdsSeed(t, weak) {
			t.Fatalf("the method does not recognize %s", weak)
		}
	}

	codec := newCodec(t, secret(0))

	for index := range uint64(ids) {
		id, err := codec.Encode(users, index)
		if err != nil {
			t.Fatal(err)
		}

		if holdsSeed(t, id) {
			t.Errorf("record %d has the recognizable ID %s", index, id)
		}
	}
}

// holdsSeed tries the 16 values of the 4 seed bits that a weak UUID does not show.
func holdsSeed(t *testing.T, id string) bool {
	t.Helper()

	text := strings.ReplaceAll(id, "-", "")

	high, err := strconv.ParseUint(text[:16], 16, 64)
	if err != nil {
		t.Fatal(err)
	}

	for hidden := range uint64(16) {
		if weakUUID(high>>16<<16|hidden<<12|high&0xfff) == id {
			return true
		}
	}

	return false
}

// weakUUID shows 60 bits of its 64-bit seed.
func weakUUID(seed uint64) string {
	mixed := seed + 0x9e3779b97f4a7c15
	mixed = (mixed ^ mixed>>30) * 0xbf58476d1ce4e5b9
	mixed = (mixed ^ mixed>>27) * 0x94d049bb133111eb
	mixed ^= mixed >> 31

	return fmt.Sprintf("%08x-%04x-4%03x-%04x-%012x", seed>>32, seed>>16&0xffff, seed&0xfff,
		0x8000|mixed>>48&0x3fff, mixed&0xffffffffffff)
}
