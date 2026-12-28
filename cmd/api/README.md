# Classfork API

Run from the repository root with the Go toolchain selected by go.work.
Anyone can create a class with a name and a password, without an account. The browser that created it gets a teacher cookie for that class only. Students join with the code, the password and their name, and a student cookie identifies one machine. Both cookies can coexist in one browser. Sessions expire after 24 hours. A teacher moves to another device with a key that works once.

A class ends when its teacher ends it, when nobody has it open for an hour, or after 24 hours. Its machines are removed then.

```sh
MACHINES=fake DB_PATH=classfork-fake.db FAKE_FAILS=0 go run ./cmd/api
```

The API listens on port 3000 by default. Fake terminals only echo input. Fake memory and timings are simulated. Set FAKE_FAILS to 0.3 to exercise failure recovery, including possible teacher startup failures. MAX_STUDENTS (40) is the room for the whole server: the students that one class can have when it is alone, less one for every other class. MAX_CLASSES (8) limits how many classes exist at once.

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
- Put MACHINES=virtax, VIRTAX_API, VIRTAX_API_KEY, MAX_STUDENTS and SECURE_COOKIES=1 in /etc/classfork/api.env with mode 0600. Keep this file outside the repository. Use a separate persistent database per provider.
- Serve through HTTPS with WebSocket support. Preserve Host. After ten wrong codes or teacher keys in a minute, an address gets "Try again in one minute" for further wrong ones. Right ones still work, because a class shares one address. After 20 wrong passwords in a minute for one class, nobody can join it until the minute is over. An address can create ten classes a minute. Do not trust arbitrary forwarded headers.
- Confirm student VMs cannot reach the API over the private network. Create a test class and fork it. Leave an editor open, restart only the test API, reconnect and verify the buffer. Test debug and reset, then 30 simultaneous terminals and the real memory graph.
- Stopping the API leaves machines running. After interrupted work, inspect resources labelled app=classfork with Teammate A and compare against SQLite. Never automatically delete unknown resources or remove lesson-ready.
