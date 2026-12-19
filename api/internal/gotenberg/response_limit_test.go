package gotenberg_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/gotenberg"
)

func TestConverterResponseLimit(t *testing.T) {
	const limit = 32 << 20
	for _, tc := range []struct {
		name string
		size int
	}{
		{"at cap", limit},
		{"one byte over", limit + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := make([]byte, tc.size)
			copy(data, "%PDF-1.4")
			data[len(data)-1] = 'X'
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				w.(http.Flusher).Flush()
				_, _ = w.Write(data)
			}))
			defer server.Close()
			got, err := gotenberg.New(server.URL).Convert(t.Context(), []byte("fixture"))
			if tc.size > limit {
				if err == nil || got != nil {
					t.Fatalf("oversized response returned %d bytes, error %v", len(got), err)
				}
			} else if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("at cap: got %d bytes, error %v", len(got), err)
			}
		})
	}
}
