package decoykey_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bpradana/utgard/internal/decoykey"
)

func TestVectors(t *testing.T) {
	t.Parallel()

	codec := newCodec(t, secret(0))

	for _, tc := range []struct {
		key  decoykey.Key
		text string
	}{
		{decoykey.Key{Decoy: 1, Window: 0}, "7cDR2LsExsNnt9iONr7g4q"},
		{decoykey.Key{Decoy: 1, Window: 660}, "5BCSotavtKkxRzPlCZIQ55"},
		{decoykey.Key{Decoy: 1, Window: 660, Record: 1}, "3CpBkF93FEGSXoGnrvhGEF"},
		{decoykey.Key{Decoy: 1, Window: 660, Record: 1<<32 - 1}, "4HBilkNsmxVMFnfBKjZ5Pw"},
		{decoykey.Key{Decoy: 2, Window: 660}, "58HjCPxHp4E2maByZr2CWR"},
	} {
		text := codec.Encode(tc.key)
		if text != tc.text {
			t.Errorf("Encode(%+v) = %q; want %q", tc.key, text, tc.text)
		}

		key, ok := codec.Decode(tc.text)
		if !ok || key != tc.key {
			t.Errorf("Decode(%q) = %+v, %v; want %+v", tc.text, key, ok, tc.key)
		}
	}
}

func TestDecodeRejects(t *testing.T) {
	t.Parallel()

	codec := newCodec(t, secret(0))

	for name, text := range map[string]string{
		"empty":           "",
		"short":           "7cDR2LsExsNnt9iONr7g4",
		"long":            "07cDR2LsExsNnt9iONr7g4q",
		"changed":         "7cDR2LsExsNnt9iONr7g4r",
		"not base62":      "7cDR2LsExsNnt9iONr7g4-",
		"2^128":           "7n42DGM5Tflk9n8mt7Fhc8",
		"above 128 bits":  strings.Repeat("z", 22),
		"largest 128 bit": "7n42DGM5Tflk9n8mt7Fhc7",
	} {
		key, ok := codec.Decode(text)
		if ok {
			t.Errorf("%s: %q decoded to %+v", name, text, key)
		}
	}
}

func TestPreviousSecretsDecodeOnly(t *testing.T) {
	t.Parallel()

	want := decoykey.Key{Decoy: 9, Window: 700, Record: 5}
	old := newCodec(t, secret(1)).Encode(want)
	rotated := newCodec(t, secret(0), secret(1))

	key, ok := rotated.Decode(old)
	if !ok || key != want {
		t.Fatalf("old key decoded to %+v, %v", key, ok)
	}

	if rotated.Encode(want) == old {
		t.Fatal("new key still uses the previous secret")
	}
}

func TestWindow(t *testing.T) {
	t.Parallel()

	const length = 30 * 24 * 60 * 60

	for unix, want := range map[int64]uint32{0: 0, length - 1: 0, length: 1, 660 * length: 660} {
		got := decoykey.Window(time.Unix(unix, 0))
		if got != want {
			t.Errorf("Window(%d) = %d; want %d", unix, got, want)
		}
	}
}

func FuzzDecode(f *testing.F) {
	codec, err := decoykey.New(secret(0))
	if err != nil {
		f.Fatal(err)
	}

	f.Add("7cDR2LsExsNnt9iONr7g4q")
	f.Add("7n42DGM5Tflk9n8mt7Fhc8")
	f.Add("")
	f.Fuzz(func(t *testing.T, text string) {
		key, ok := codec.Decode(text)
		if ok && codec.Encode(key) != text {
			t.Fatalf("%q decoded to %+v, which encodes to %q", text, key, codec.Encode(key))
		}
	})
}

func newCodec(t *testing.T, current []byte, previous ...[]byte) *decoykey.Codec {
	t.Helper()

	codec, err := decoykey.New(current, previous...)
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
