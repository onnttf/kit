# HTTP downloads

By default, `download` follows the redirect policy of its HTTP client.
Use `WithHTTPClient` with an `http.Client.CheckRedirect` callback to
restrict redirect targets. The runnable
[example](example_test.go) allows same-origin redirects, rejects a different
origin, and bounds the number of redirects.

`CheckRedirect` does not run for the initial URL. If downloads must stay
within an allowlist, validate the initial URL and every redirect target.

Default clients and the package-level `Bytes` and `File` helpers share
the connection pool of `http.DefaultTransport`. Headers, timeouts and size
limits remain local to each client. Use `WithHTTPClient` with a dedicated
transport when you need a separate pool.

Both `Bytes` and `File` reject a `Content-Length` above the configured limit
before reading the body. They also enforce the limit while
reading, including when the response omits the header. Both paths return
an error matching `ErrTooLarge`.

## Verification

Use local HTTP endpoints and temporary files. Check responses at and above
the byte limit. After a failed overwrite, check the original file and
verify that no temporary files remain before retrying. See the
[package tests](download_test.go).
