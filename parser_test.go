package baraka

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

type ParserTest struct {
	parser         *Parser
	expectedLength int
}

func TestParserParse(t *testing.T) {
	raw := RawMultipartPlainText

	tests := []ParserTest{
		{
			DefaultParser(),
			2,
		},
		{
			DefaultParser().SetFilter(NewExtensionFilter(".jpg", ".png")).SetInspector(NewDefaultInspector(512)),
			0,
		},
	}

	for _, test := range tests {
		req := CreateHTTPRequest(raw)
		request, err := test.parser.Parse(req)
		if err != nil {
			t.Error(err)
		}
		assert.Equal(t, test.expectedLength, len(request.parts), "parts length is not equal to expected parts length")
	}
}

type chunkedReader struct {
	data  []byte
	sizes []int
	pos   int
	reads []int
}

func (r *chunkedReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}

	chunkSize := r.sizes[len(r.reads)]
	if chunkSize > len(p) {
		chunkSize = len(p)
	}

	if remaining := len(r.data) - r.pos; chunkSize > remaining {
		chunkSize = remaining
	}

	n := copy(p, r.data[r.pos:r.pos+chunkSize])
	r.pos += n
	r.reads = append(r.reads, n)

	return n, nil
}

func TestParserParseChunkedPart(t *testing.T) {
	const boundary = "ChunkedBoundary"

	payload := []byte("abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHI")
	header := strings.NewReader("--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"file\"; filename=\"test.txt\"\r\n" +
		"Content-Type: text/plain\r\n\r\n")
	reader := &chunkedReader{
		data:  payload,
		sizes: []int{1, 7, 37},
	}
	footer := strings.NewReader("\r\n--" + boundary + "--\r\n")
	body := io.MultiReader(header, reader, footer)

	req, err := http.NewRequest("POST", "http://test.com", body)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req.Header.Set("Content-Type", `multipart/form-data; boundary="`+boundary+`"`)

	parsed, err := DefaultParser().Parse(req)
	if err != nil {
		t.Fatalf("Parse returned unexpected error: %v", err)
	}

	form, err := parsed.GetForm("file")
	if err != nil {
		t.Fatalf("failed to get form: %v", err)
	}
	if len(form) != 1 {
		t.Fatalf("expected 1 part, got %d", len(form))
	}

	part := form[0]
	assert.Equal(t, len(payload), part.Size, "part size should equal payload length")
	assert.True(t, bytes.Equal(payload, part.Content), "part content should equal payload")
	assert.False(t, bytes.Contains(part.Content, []byte{0}), "part content should not contain NUL bytes")
	assert.Equal(t, []int{1, 7, 37}, reader.reads, "payload should be read in 1, 7, and 37 byte chunks")
}
