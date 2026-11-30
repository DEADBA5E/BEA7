package plugin

import (
	"context"
	"os"
	"os/exec"
	"time"

	"github.com/cockroachdb/errors"
	"github.com/hashicorp/go-hclog"
	goplugin "github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/backend/plugin/pb"
)

const (
	ProtocolVersion = 1
	maxMessage      = 1 << 30
	pluginName      = "backend"
)

var Handshake = goplugin.HandshakeConfig{
	MagicCookieKey:   "DEADBEA7_BACKEND",
	MagicCookieValue: "a6f1e5c2-deadbea7-backend",
	ProtocolVersion:  ProtocolVersion,
}

type grpcPlugin struct {
	goplugin.NetRPCUnsupportedPlugin
	impl backend.Backend
}

func (p *grpcPlugin) GRPCServer(_ *goplugin.GRPCBroker, s *grpc.Server) error {
	pb.RegisterBackendServer(s, &server{impl: p.impl})
	return nil
}

func (*grpcPlugin) GRPCClient(_ context.Context, _ *goplugin.GRPCBroker, c *grpc.ClientConn) (any, error) {
	return pb.NewBackendClient(c), nil
}

func Serve(b backend.Backend) {
	go exitWithParent(os.Getppid())
	goplugin.Serve(&goplugin.ServeConfig{
		GRPCServer:      goplugin.DefaultGRPCServer,
		HandshakeConfig: Handshake,
		Plugins:         goplugin.PluginSet{pluginName: &grpcPlugin{impl: b}},
	})
}

// ! A backend whose host died (killed, crashed) must not linger: it would hold a rekordbox
// ! runtime or the model weights in memory forever.
func exitWithParent(ppid int) {
	for range time.Tick(time.Second) {
		if os.Getppid() != ppid {
			os.Exit(1)
		}
	}
}

type server struct {
	pb.UnimplementedBackendServer
	impl backend.Backend
}

func (s *server) Info(ctx context.Context, _ *pb.InfoRequest) (*pb.InfoResponse, error) {
	i, err := s.impl.Info(ctx)
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	return infoToPB(i), nil
}

func (s *server) Analyze(ctx context.Context, r *pb.AnalyzeRequest) (*pb.AnalyzeResponse, error) {
	res, err := s.impl.Analyze(ctx, requestFromPB(r))
	if err != nil {
		return nil, toStatus(ctx, err)
	}
	return resultToPB(res), nil
}

func toStatus(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return status.FromContextError(ctx.Err()).Err()
	}
	return status.Error(codes.Unknown, err.Error())
}

func Open(path string) (backend.Backend, error) { return Start(exec.Command(path)) }

func Start(cmd *exec.Cmd) (backend.Backend, error) {
	c := goplugin.NewClient(&goplugin.ClientConfig{
		AllowedProtocols: []goplugin.Protocol{goplugin.ProtocolGRPC},
		Cmd:              cmd,
		GRPCDialOptions:  []grpc.DialOption{grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(maxMessage))},
		HandshakeConfig:  Handshake,
		Logger:           hclog.New(&hclog.LoggerOptions{Level: hclog.Warn, Name: "deadbea7", Output: os.Stderr}),
		Plugins:          goplugin.PluginSet{pluginName: &grpcPlugin{}},
		SyncStderr:       os.Stderr,
	})
	rpc, err := c.Client()
	if err != nil {
		c.Kill()
		return nil, errors.Wrapf(err, "plugin: start %s", cmd.Path)
	}
	raw, err := rpc.Dispense(pluginName)
	if err != nil {
		c.Kill()
		return nil, errors.Wrapf(err, "plugin: start %s", cmd.Path)
	}
	return &client{c: c, path: cmd.Path, rpc: raw.(pb.BackendClient)}, nil
}

type client struct {
	c    *goplugin.Client
	path string
	rpc  pb.BackendClient
}

func (c *client) Info(ctx context.Context) (*backend.Info, error) {
	r, err := c.rpc.Info(ctx, &pb.InfoRequest{})
	if err != nil {
		return nil, c.fromStatus(ctx, err)
	}
	return infoFromPB(r), nil
}

func (c *client) Analyze(ctx context.Context, r *backend.Request) (*backend.Result, error) {
	res, err := c.rpc.Analyze(ctx, requestToPB(r))
	if err != nil {
		return nil, c.fromStatus(ctx, err)
	}
	out, err := resultFromPB(res)
	if err != nil {
		return nil, errors.Wrap(err, c.path)
	}
	return out, nil
}

func (c *client) Close() error {
	c.c.Kill()
	return nil
}

// ! The plugin enforces the call's deadline too and can end the stream a moment before the host's
// ! own timer fires, so a passed deadline is reported as such whatever the stream said.
func (c *client) fromStatus(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if d, ok := ctx.Deadline(); ok && !time.Now().Before(d) {
		return context.DeadlineExceeded
	}
	if s, ok := status.FromError(err); ok {
		return errors.Newf("%s: %s", c.path, s.Message())
	}
	return errors.Wrap(err, c.path)
}
