# Contributing

Adding a call is dull on purpose. Five steps, with `Disk.Get` as the
example:

1. Move the operation from `notCovered` to `covered` in
   `coverage_test.go`. The coverage test now fails until the call exists
   and is listed once.
2. Add the method to the service's file (`disk.go`), one API call, under
   the API's own name. Refuse a bad value before anything is sent, with
   `invalid(...)`.
3. Convert the answer in the same file (`diskOut`). No generated type may
   appear in the public API.
4. Add a test beside it (`disk_test.go`) against the fake in
   `fake_test.go`; extend the fake's service struct if the operation is
   new there.
5. Run `gofmt -l .`, `go vet ./...` and `go test -race ./...` from
   `sdk/go`. Update the covered table in `README.md`.

When virtax releases a new version, change `VERSION` in `generate` (the
one place it is written), run `./generate`, and let the coverage test name
any operation the new API added.
