# Classfork API

Run from the repository root with the Go toolchain selected by go.work.
Set TEACHER_PASSWORD privately in the environment. All teachers share that password and can manage every class. A student cookie identifies one machine. Both cookies can coexist in one browser. Sessions expire after 24 hours.

```sh
MACHINES=fake DB_PATH=classfork-fake.db FAKE_FAILS=0 go run ./cmd/api
```

The API listens on port 3000 by default. Fake terminals only echo input. Fake memory and timings are simulated. Set FAKE_FAILS to 0.3 to exercise failure recovery, including possible teacher startup failures. Set MAX_STUDENTS to override the default of 40 per class.

Serve the frontend and API on the same origin. During development proxy /api including WebSocket upgrades and preserve the original Host. For a production build, place the frontend under apps/web/dist. The static server falls back to index.html for client routes.

## Checks

```sh
go vet ./...
go test -race ./...
(cd sdk/go && npm ci --prefix internal/faketest --ignore-scripts && go vet ./... && go test -race ./...)
```

The API tests use temporary databases and fake machines. See AGENTS.md at the repository root for the exact route and socket contract.

## Real server checklist

- Build with `go build -o /tmp/classfork-api ./cmd/api`. Install the binary as /opt/classfork/bin/api and the frontend under /opt/classfork/apps/web/dist. Use the accompanying classfork-api.service with an unprivileged classfork user.
- Put MACHINES=virtax, VIRTAX_API, VIRTAX_API_KEY, TEACHER_PASSWORD and SECURE_COOKIES=1 in /etc/classfork/api.env with mode 0600. Keep this file outside the repository. Use a separate persistent database per provider.
- Serve through HTTPS with WebSocket support. Preserve Host. After ten wrong passwords or class codes in a minute, an address gets "Try again in one minute" for further wrong ones. A right password or code always works, because a class shares one address, so TEACHER_PASSWORD must be long and random. Do not trust arbitrary forwarded headers.
- Confirm student VMs cannot reach the API over the private network. Create a test class and fork it. Leave an editor open, restart only the test API, reconnect and verify the buffer. Test debug and reset, then 30 simultaneous terminals and the real memory graph.
- Stopping the API leaves machines running. After interrupted work, inspect resources labelled app=classfork with Teammate A and compare against SQLite. Never automatically delete unknown resources or remove lesson-ready.
