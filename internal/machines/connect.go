package machines

import (
	"context"

	virtax "github.com/shellhaki/classfork/sdk/go"
)

func Connect(ctx context.Context) (Machines, func(), error) {
	client, err := virtax.Connect(ctx, virtax.Options{})
	if err != nil {
		return nil, nil, err
	}
	return New(client), func() { client.Close() }, nil
}
