package learn

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
)

const maxSampleLength = 1 << 20

var (
	errTooLong    = errors.New("sample exceeds 1 MiB")
	errStatusLine = errors.New(`sample must start with a status line such as "HTTP/1.1 200 OK"; save it with curl -i`)
)

// Sample is one captured response.
type Sample struct {
	status int
	header http.Header
	body   []byte
}

// Parse reads a response in the format that "curl -i" saves.
func Parse(data []byte) (Sample, error) {
	if len(data) > maxSampleLength {
		return Sample{}, errTooLong
	}

	reader := textproto.NewReader(bufio.NewReader(bytes.NewReader(data)))

	line, err := reader.ReadLine()
	if err != nil {
		return Sample{}, fmt.Errorf("read status line: %w", errStatusLine)
	}

	protocol, rest, _ := strings.Cut(line, " ")
	code, _, _ := strings.Cut(rest, " ")

	status, err := strconv.Atoi(code)
	if err != nil || !strings.HasPrefix(protocol, "HTTP/") {
		return Sample{}, errStatusLine
	}

	header, err := reader.ReadMIMEHeader()
	if err != nil && !errors.Is(err, io.EOF) {
		return Sample{}, fmt.Errorf("read headers: %w", err)
	}

	body, err := io.ReadAll(reader.R)
	if err != nil {
		return Sample{}, fmt.Errorf("read body: %w", err)
	}

	return Sample{status: status, header: http.Header(header), body: body}, nil
}
