package download_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"time"

	"github.com/onnttf/kit/download"
)

func ExampleWithHTTPClient() {
	var destinationHits atomic.Int32
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		destinationHits.Add(1)
		_, _ = io.WriteString(w, "other origin")
	}))
	defer destination.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/same-origin":
			http.Redirect(w, r, "/file", http.StatusFound)
		case "/other-origin":
			http.Redirect(w, r, destination.URL, http.StatusFound)
		case "/file":
			_, _ = io.WriteString(w, "file contents")
		}
	}))
	defer origin.Close()

	blocked := errors.New("cross-origin redirect")
	httpClient := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			initial := via[0].URL
			if req.URL.Scheme != initial.Scheme || req.URL.Host != initial.Host {
				return blocked
			}
			return nil
		},
	}
	client := download.New(download.WithHTTPClient(httpClient))
	ctx := context.Background()

	data, err := client.Bytes(ctx, origin.URL+"/same-origin")
	fmt.Printf("same origin: %s (%v)\n", data, err)

	_, err = client.Bytes(ctx, origin.URL+"/other-origin")
	fmt.Println("other origin blocked:", errors.Is(err, blocked))
	fmt.Println("other origin requests:", destinationHits.Load())

	// Output:
	// same origin: file contents (<nil>)
	// other origin blocked: true
	// other origin requests: 0
}
