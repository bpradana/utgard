package utgard

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const (
	idField  = "id"
	keyField = "api_key"
)

var errValue = errors.New("unsupported field value")

func (e *Engine) renderList(kind string, open []byte, count uint64, page pageRequest) ([]byte, error) {
	start, end := page.bounds(count)
	records := []byte{'['}

	for index := start; index < end; index++ {
		if index > start {
			records = append(records, ',')
		}

		var err error

		records, err = e.appendRecord(records, kind, index, "")
		if err != nil {
			return nil, err
		}
	}

	return e.list.wrap(open, append(records, ']'), page, count), nil
}

// appendRecord writes the ID, the source's fields in order, and the key when there is one.
func (e *Engine) appendRecord(body []byte, kind string, index uint64, key string) ([]byte, error) {
	item, err := e.source.Record(kind, index)
	if err != nil {
		return nil, fmt.Errorf("read %s %d: %w", kind, index, err)
	}

	fields := append([]Field{{Name: idField, Value: Ref{Kind: kind, Index: index}}}, item.Fields...)
	if key != "" {
		fields = append(fields, Field{Name: keyField, Value: key})
	}

	body = append(body, '{')

	for position, field := range fields {
		if position > 0 {
			body = append(body, ',')
		}

		body, err = e.appendField(body, field)
		if err != nil {
			return nil, fmt.Errorf("render %s %d: %w", kind, index, err)
		}
	}

	return append(body, '}'), nil
}

func (e *Engine) appendField(body []byte, field Field) ([]byte, error) {
	value, err := e.plainValue(field.Value)
	if err != nil {
		return nil, fmt.Errorf("field %q: %w", field.Name, err)
	}

	name, err := json.Marshal(e.profile.fieldName(field.Name))
	if err != nil {
		return nil, fmt.Errorf("field name %q: %w", field.Name, err)
	}

	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("field %q: %w", field.Name, err)
	}

	return append(append(append(body, name...), ':'), encoded...), nil
}

// plainValue replaces references with IDs and rejects types that a Source may not return.
func (e *Engine) plainValue(value any) (any, error) {
	switch typed := value.(type) {
	case nil, string, bool, int, int64, uint64, float64, time.Time:
		return typed, nil
	case Ref:
		id, err := e.ids.Encode(typed.Kind, typed.Index)
		if err != nil {
			return nil, fmt.Errorf("reference to %s: %w", typed.Kind, err)
		}

		if e.profile.IDs.Style == IntegerIDs {
			return json.Number(id), nil
		}

		return id, nil
	case []any:
		return e.plainValues(typed)
	default:
		return nil, fmt.Errorf("%T: %w", value, errValue)
	}
}

func (e *Engine) plainValues(values []any) ([]any, error) {
	plain := make([]any, len(values))

	for i, value := range values {
		var err error

		plain[i], err = e.plainValue(value)
		if err != nil {
			return nil, err
		}
	}

	return plain, nil
}
