package recordid_test

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/bpradana/utgard/internal/recordid"
)

const count = 500

func TestIntegerIDs(t *testing.T) {
	t.Parallel()

	codec := newFormat(t, recordid.Format{Style: recordid.Integer}, secret(0), secret(1))
	first := encode(t, codec, users, 0)

	start, err := strconv.Atoi(first)
	if err != nil || start < 1 {
		t.Fatalf("first ID is %q: %v", first, err)
	}

	if got := encode(t, codec, users, 7); got != strconv.Itoa(start+7) {
		t.Errorf("record 7 has ID %s, want %d", got, start+7)
	}

	if encode(t, codec, services, 0) == first {
		t.Error("two kinds start at the same number")
	}

	old := encode(t, newFormat(t, recordid.Format{Style: recordid.Integer}, secret(1)), users, 3)

	index, ok := codec.Decode(users, old, count)
	if !ok || index != 3 {
		t.Errorf("ID from the previous secret decoded to %d, %v", index, ok)
	}
}

func TestPrefixedIDs(t *testing.T) {
	t.Parallel()

	format := recordid.Format{Style: recordid.Prefixed, Prefixes: map[string]string{services: "app"}}
	codec := newFormat(t, format, secret(0))

	for kind, pattern := range map[string]string{
		users:          `^usr_[0-9A-Za-z]{22}$`,
		services:       `^app_[0-9A-Za-z]{22}$`,
		"audit_events": `^adt_[0-9A-Za-z]{22}$`,
		"io":           `^io_[0-9A-Za-z]{22}$`,
		"V2":           `^v_[0-9A-Za-z]{22}$`,
		"42":           `^id_[0-9A-Za-z]{22}$`,
	} {
		id := encode(t, codec, kind, 1)
		if !regexp.MustCompile(pattern).MatchString(id) {
			t.Errorf("%s: unexpected ID %q", kind, id)
		}
	}

	swapped := "usr" + encode(t, codec, services, 1)[3:]

	_, ok := codec.Decode(users, swapped, count)
	if ok {
		t.Errorf("%q from another kind was accepted", swapped)
	}
}

func styles() []recordid.Style {
	return []recordid.Style{recordid.UUID, recordid.Integer, recordid.Prefixed}
}

func TestFormatsRoundTrip(t *testing.T) {
	t.Parallel()

	for _, style := range styles() {
		codec := newFormat(t, recordid.Format{Style: style}, secret(0))

		for index := range uint64(count) {
			id := encode(t, codec, users, index)

			got, ok := codec.Decode(users, id, count)
			if !ok || got != index || !codec.Shaped(id) {
				t.Fatalf("%s: index %d has ID %q, which decodes to %d, %v", style, index, id, got, ok)
			}
		}
	}
}

func TestFormatsRejectOtherText(t *testing.T) {
	t.Parallel()

	for _, style := range styles() {
		codec := newFormat(t, recordid.Format{Style: style}, secret(0))

		for _, text := range []string{"", "login", "-1", "1.5", "usr_", "99999999999999999999"} {
			_, ok := codec.Decode(users, text, count)
			if ok || codec.Shaped(text) {
				t.Errorf("%s: %q was accepted", style, text)
			}
		}
	}
}

func FuzzFormats(f *testing.F) {
	f.Add("1042")
	f.Add("usr_7cDR2LsExsNnt9iONr7g4q")
	f.Fuzz(func(t *testing.T, id string) {
		for _, style := range []recordid.Style{recordid.Integer, recordid.Prefixed} {
			codec := newFormat(t, recordid.Format{Style: style}, secret(0))

			index, ok := codec.Decode(users, id, count)
			if ok && encode(t, codec, users, index) != id {
				t.Fatalf("%s: %q decoded to %d", style, id, index)
			}
		}
	})
}

func encode(t *testing.T, codec *recordid.Codec, kind string, index uint64) string {
	t.Helper()

	id, err := codec.Encode(kind, index)
	if err != nil {
		t.Fatal(err)
	}

	return id
}

func newFormat(t *testing.T, format recordid.Format, current []byte, previous ...[]byte) *recordid.Codec {
	t.Helper()

	codec, err := recordid.New(format, current, previous...)
	if err != nil {
		t.Fatal(err)
	}

	return codec
}
