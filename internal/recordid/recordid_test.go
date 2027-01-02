package recordid_test

import (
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
