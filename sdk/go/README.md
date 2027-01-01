# virtax for Go

An unofficial, community Go SDK for virtax, a virtualization platform for
fast microVMs. virtax has official SDKs for TypeScript, Rust and Python; it
has none for Go, so we wrote this one for the virtax hackathon. It speaks
to the control API of virtax 0.1.21.

## Install

```sh
go get github.com/shellhaki/classfork/sdk/go
```

It needs Go 1.27 or later. Its only dependencies are
`google.golang.org/grpc`, `google.golang.org/protobuf` and
`google.golang.org/genproto/googleapis/rpc`.

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	virtax "github.com/shellhaki/classfork/sdk/go"
)

func main() {
	ctx := context.Background()
	// VIRTAX_API names the cluster's API and VIRTAX_API_KEY proves who calls.
	client, err := virtax.Connect(ctx, virtax.Options{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	// Fork the point named by the first argument, on its own network,
	// with nothing allowed out.
	network, err := client.Network.Create(ctx, virtax.Described{Name: "fork"})
	if err != nil {
		log.Fatal(err)
	}
	machine, err := client.Machine.Fork(ctx, virtax.PointID(os.Args[1]), virtax.ForkSpec{
		Described: virtax.Described{Name: "fork"},
		Nets: []virtax.Net{{
			Name: "main", Network: network.ID,
			Egress: &virtax.Egress{Everything: false},
		}},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(machine.ID, "is", machine.Phase, "on", machine.On)
}
```

An endpoint written as `https://name` uses TLS on port 443. A bare host or
IP uses plain gRPC on port 7400 and sends the API key unencrypted, so it
is only for the server itself or a private network.

## What you can do

- Make and remove networks, disks from images, and points.
- Create machines from an image or a point, capture points, stop,
  hibernate, wake and remove machines, and set what may leave a net.
- Fork a point into a running machine with one call, `Machine.Fork`, and
  remove a machine with its disks with `Machine.RemoveAll`.
- Run commands and open shells inside a machine, kept by name so they can
  be joined again with `Inside.Attach`.
- Read the cluster's nodes and their memory.

| Service | Covered | Not yet |
|---|---|---|
| Machine | Create, Get, List, Remove, Stop, Hibernate, Wake, Capture, Egress | Update, Start, Pause, Resume, Move, Back, Resize, Plug, Unplug, Names, Console, Moving |
| Inside | Exec, Join | Tunnel, Logs, Call, Environment, Services |
| Disk | FromImage, Copy, Get, Ready, Remove | Create, FromUrl, Grow, List, Update, Pin, Unpin |
| Point | Get, List, Ready, Remove | Update, Pin, Unpin |
| Network | Create, List, Remove | Get, Update |
| Cluster | Nodes, Events (through Machine.Until) | Join, Drain, Exclude, Include, Leave, Node, Undrain, Leadership, Version, Pool, Totals |

Tested against virtax's fake control server. Classfork, `cmd/bench` and
`cmd/futures` in this repository also run on it against real virtax 0.1.24
servers. Their results are in `docs/results.md`.

## Failures

Every failure is a `*virtax.Error` of one of six classes, `invalid`,
`missing`, `conflict`, `exhausted`, `forbidden` and `unavailable`. It
carries the API's own code, words and fields, so a program matches on what
it can act on:

```go
package main

import (
	"context"
	"errors"
	"fmt"

	virtax "github.com/shellhaki/classfork/sdk/go"
)

func check(ctx context.Context, client *virtax.Client) {
	_, err := client.Disk.Get(ctx, "dsk_0000000000000000")
	var failure *virtax.Error
	if errors.As(err, &failure) && failure.Code == "no-such-disk" {
		fmt.Println("gone:", failure)
	}
	if errors.Is(err, virtax.ErrMissing) {
		fmt.Println("missing")
	}
}
```

## How it maps to the API

One SDK call is one call of the control API, `client.<Service>.<Operation>`
in the API's own names, except for a few conveniences (`Machine.Until`,
`Machine.Fork`, `Machine.RemoveAll`, `Inside.Run`, `Inside.Attach`), which
say in their doc comments which calls they make. Asking and waiting are
separate: `Create` answers when virtax has taken it, `Until` and `Ready`
wait. A bad value is refused before anything is sent, and a number is
never cut or changed silently. Nothing is logged, and importing the
package changes nothing global.

The protocol definitions are the source: `internal/pb` is generated from
the definitions in the `virtax` npm package by `./generate` and committed,
because Go modules have no build step. Nothing generated is edited.

## License

Apache-2.0
