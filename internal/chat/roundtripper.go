package chat

import (
	"bufio"
	"io"
	"net/http"
	"strings"
)

type ollamaReasoningRoundTripper struct {
	next http.RoundTripper
}

func (rt *ollamaReasoningRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := rt.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}

	contentType := resp.Header.Get("Content-Type")
	if strings.Contains(contentType, "text/event-stream") || strings.Contains(contentType, "application/json") {
		resp.Body = newOllamaReasoningReader(resp.Body)
	}

	return resp, nil
}

type ollamaReasoningReader struct {
	io.Reader
	body io.ReadCloser
}

func (r *ollamaReasoningReader) Close() error {
	return r.body.Close()
}

func newOllamaReasoningReader(body io.ReadCloser) io.ReadCloser {
	pr, pw := io.Pipe()

	go func() {
		defer body.Close()
		defer pw.Close()

		scanner := bufio.NewScanner(body)
		buf := make([]byte, 64*1024)
		scanner.Buffer(buf, 1024*1024)

		for scanner.Scan() {
			line := scanner.Text()
			modified := strings.ReplaceAll(line, `"reasoning":`, `"reasoning_content":`)
			_, err := pw.Write([]byte(modified + "\n"))
			if err != nil {
				return
			}
		}
	}()

	return &ollamaReasoningReader{
		Reader: pr,
		body:   body,
	}
}
