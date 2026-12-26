package virtax

import (
	"context"
	"crypto/tls"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	clusterpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/cluster"
	diskpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/disk"
	insidepb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/inside"
	machinepb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/machine"
	networkpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/network"
	pointpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/point"
)

// Options says where the API is and who calls. Endpoint empty reads
// VIRTAX_API and APIKey empty reads VIRTAX_API_KEY, as vx reads them.
type Options struct {
	Endpoint string
	APIKey   string

	// port overrides the port a bare host is dialed on. Tests use it to
	// reach a fake on a free port; the public endpoint forms refuse ports.
	port int
}

// Client is a connection to a virtax cluster's control API. One field for
// each service of the API, under the API's own name. One Client is safe for
// use by many goroutines.
type Client struct {
	Machine *MachineService
	Inside  *InsideService
	Disk    *DiskService
	Point   *PointService
	Network *NetworkService
	Cluster *ClusterService

	conn   *grpc.ClientConn
	apiKey string

	// noLeaderLimit is how long a unary call retries NoLeader. Tests
	// shorten it; Connect sets 10 seconds.
	noLeaderLimit time.Duration
}

// MachineService is the Machine service of the API.
type MachineService struct{ client *Client }

// InsideService is the Inside service of the API.
type InsideService struct{ client *Client }

// DiskService is the Disk service of the API.
type DiskService struct{ client *Client }

// PointService is the Point service of the API.
type PointService struct{ client *Client }

// NetworkService is the Network service of the API.
type NetworkService struct{ client *Client }

// ClusterService is the Cluster service of the API.
type ClusterService struct{ client *Client }

func (c *Client) machines() machinepb.MachineClient { return machinepb.NewMachineClient(c.conn) }
func (c *Client) insides() insidepb.InsideClient    { return insidepb.NewInsideClient(c.conn) }
func (c *Client) disks() diskpb.DiskClient          { return diskpb.NewDiskClient(c.conn) }
func (c *Client) points() pointpb.PointClient       { return pointpb.NewPointClient(c.conn) }
func (c *Client) networks() networkpb.NetworkClient { return networkpb.NewNetworkClient(c.conn) }
func (c *Client) clusters() clusterpb.ClusterClient { return clusterpb.NewClusterClient(c.conn) }

// Connect opens a client to the API. An endpoint written as https://name
// uses TLS on port 443. A bare host or IP uses plain gRPC on port 7400 and
// sends the API key unencrypted, so it is only for the server itself or a
// private network. An endpoint with a path or a port is refused with class
// invalid and code not-an-api, and no endpoint at all fails at once with
// code no-api. Connect does not wait for the API to answer; the first call
// does.
func Connect(ctx context.Context, opts Options) (*Client, error) {
	endpoint := opts.Endpoint
	if endpoint == "" {
		endpoint = os.Getenv("VIRTAX_API")
	}
	if endpoint == "" {
		return nil, invalid("Connect", "no-api", "no API given: set Options.Endpoint or VIRTAX_API")
	}
	key := opts.APIKey
	if key == "" {
		key = os.Getenv("VIRTAX_API_KEY")
	}
	target, secure, err := dialTarget(endpoint, opts.port)
	if err != nil {
		return nil, err
	}
	var creds credentials.TransportCredentials
	if secure {
		creds = credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	} else {
		creds = insecure.NewCredentials()
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, failure("Connect", err)
	}
	client := &Client{conn: conn, apiKey: key, noLeaderLimit: 10 * time.Second}
	client.Machine = &MachineService{client}
	client.Inside = &InsideService{client}
	client.Disk = &DiskService{client}
	client.Point = &PointService{client}
	client.Network = &NetworkService{client}
	client.Cluster = &ClusterService{client}
	return client, nil
}

func dialTarget(endpoint string, testPort int) (string, bool, error) {
	refuse := func() (string, bool, error) {
		return "", false, invalid("Connect", "not-an-api", "%s is not https:// and a name, or a bare host, written without a port or a path", endpoint)
	}
	if host, ok := strings.CutPrefix(endpoint, "https://"); ok {
		if host == "" || strings.ContainsAny(host, "/:@") || net.ParseIP(host) != nil {
			return refuse()
		}
		for _, label := range strings.Split(strings.TrimSuffix(host, "."), ".") {
			if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return refuse()
			}
			for _, r := range label {
				if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
					return refuse()
				}
			}
		}
		return net.JoinHostPort(host, "443"), true, nil
	}
	if strings.Contains(endpoint, "://") || strings.ContainsAny(endpoint, "/@") {
		return refuse()
	}
	if _, _, err := net.SplitHostPort(endpoint); err == nil {
		return refuse()
	}
	if strings.Contains(endpoint, ":") && net.ParseIP(endpoint) == nil {
		return refuse()
	}
	port := 7400
	if testPort != 0 {
		port = testPort
	}
	return net.JoinHostPort(endpoint, strconv.Itoa(port)), false, nil
}

// Close lets go of the connection. Calls after Close fail.
func (c *Client) Close() error {
	if c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// withKey puts the API key on a call, as authorization: Bearer <key>.
func (c *Client) withKey(ctx context.Context) context.Context {
	if c.apiKey == "" {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+c.apiKey)
}
