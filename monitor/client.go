package monitor

import (
	"context"

	comethttp "github.com/cometbft/cometbft/rpc/client/http"
	ctypes "github.com/cometbft/cometbft/rpc/core/types"
	comettypes "github.com/cometbft/cometbft/types"
)

var (
	abciSocketPath string = "/websocket"
)

type BlockEventClient interface {
	Start() error
	Subscribe(ctx context.Context) (<-chan ctypes.ResultEvent, error)
}

type CometClient struct {
	inner *comethttp.HTTP
}

func NewCometClient(addr string) (BlockEventClient, error) {
	c, err := comethttp.New(addr, abciSocketPath)
	if err != nil {
		return nil, err
	}
	return &CometClient{inner: c}, nil
}

func (c *CometClient) Start() error {
	return c.inner.Start()
}

func (c *CometClient) Subscribe(ctx context.Context) (<-chan ctypes.ResultEvent, error) {
	return c.inner.Subscribe(ctx, "", comettypes.EventQueryNewBlockHeader.String())
}
