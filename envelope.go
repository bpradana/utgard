package utgard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

var (
	errFields     = errors.New("envelope fields must be one JSON object")
	errFieldName  = errors.New("envelope fields must have unique names that no data, record or paging field uses")
	errFieldsBare = errors.New("a bare list has no place for envelope fields")
	errNoRecord   = errors.New("envelope fields need the name of the record field")
	errRecordName = errors.New("the record field must not have a dot in its name")
)

// Envelope surrounds successful lists and single records. The zero value adds nothing.
type Envelope struct {
	// Fields is a JSON object of constant fields. They come first, in the given order. Every visitor sees the same
	// values, so leave out request IDs, timestamps and personal data. They need a name in Record.
	Fields json.RawMessage `json:"fields,omitempty"`
	// Record names the field that holds a single record. Empty returns the record by itself.
	Record string `json:"record,omitempty"`
}

// envelope holds the JSON before the data of one decoy. It starts with the brace of the object.
type envelope struct {
	list   []byte // Ends before the name of the data field.
	record []byte // Ends after the name of the record field. Nil leaves a record as it is.
}

// envelopes prepares the envelope of each decoy by its ID. The profile is checked even if every decoy replaces it.
func (c Config) envelopes() (map[uint16]envelope, error) {
	common, err := c.Profile.envelope(c.Profile.Envelope.Fields)
	if err != nil {
		return nil, fmt.Errorf("host profile: %w", err)
	}

	prepared := make(map[uint16]envelope, len(c.Decoys))

	for _, decoy := range c.Decoys {
		prepared[decoy.ID] = common

		if decoy.EnvelopeFields == nil {
			continue
		}

		prepared[decoy.ID], err = c.Profile.envelope(decoy.EnvelopeFields)
		if err != nil {
			return nil, fmt.Errorf("decoy %s: %w", decoy.Path, err)
		}
	}

	return prepared, nil
}

func (p HostProfile) envelope(fields json.RawMessage) (envelope, error) {
	if strings.Contains(p.Envelope.Record, ".") {
		return envelope{}, errRecordName
	}

	prefix := []byte{'{'}

	if fields != nil {
		err := p.validateFields(fields)
		if err != nil {
			return envelope{}, err
		}

		prefix = openObject(fields)
	}

	if p.Envelope.Record == "" {
		return envelope{list: prefix, record: nil}, nil
	}

	name, err := json.Marshal(p.Envelope.Record)
	if err != nil {
		return envelope{}, fmt.Errorf("record field: %w", err)
	}

	return envelope{list: prefix, record: append(append(slices.Clone(prefix), name...), ':')}, nil
}

func (p HostProfile) validateFields(fields json.RawMessage) error {
	names, err := objectNames(fields)

	switch {
	case err != nil:
		return err
	case p.List.Bare:
		return errFieldsBare
	case p.Envelope.Record == "":
		return errNoRecord
	}

	used := map[string]bool{p.Envelope.Record: true}

	for _, name := range p.List.withDefaults(p).names() {
		parent, _, _ := strings.Cut(name, ".")
		used[parent] = true
	}

	for _, name := range names {
		if used[name] {
			return fmt.Errorf("%q: %w", name, errFieldName)
		}

		used[name] = true
	}

	return nil
}

// objectNames returns the names in a JSON object in order, without those of inner objects.
func objectNames(object json.RawMessage) ([]string, error) {
	if !json.Valid(object) {
		return nil, errFields
	}

	decoder := json.NewDecoder(bytes.NewReader(object))

	open, err := decoder.Token()
	if err != nil || open != json.Delim('{') {
		return nil, errFields
	}

	var names []string

	for decoder.More() {
		var skipped json.RawMessage

		name, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("read envelope fields: %w", err)
		}

		err = decoder.Decode(&skipped)
		if err != nil {
			return nil, fmt.Errorf("read envelope fields: %w", err)
		}

		names = append(names, fmt.Sprint(name))
	}

	return names, nil
}

// openObject returns a valid JSON object without spaces and its last brace, ready for another field.
func openObject(object json.RawMessage) []byte {
	var compact bytes.Buffer

	_ = json.Compact(&compact, object) //nolint:errcheck // The object is valid.

	opened := bytes.TrimSuffix(compact.Bytes(), []byte{'}'})
	if len(opened) > 1 {
		opened = append(opened, ',')
	}

	return opened
}

// wrapRecord puts an encoded record in the envelope.
func (e envelope) wrapRecord(record []byte) []byte {
	if e.record == nil {
		return record
	}

	return append(slices.Concat(e.record, record), '}')
}
