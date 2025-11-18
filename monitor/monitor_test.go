package monitor

import (
	"context"
	"testing"
	"time"

	coretypes "github.com/cometbft/cometbft/rpc/core/types"
	ctypes "github.com/cometbft/cometbft/rpc/core/types"
	comettypes "github.com/cometbft/cometbft/types"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
)

func newTestMonitor(t *testing.T) (*Monitor, *ChainStatusSync) {
	tolerance := time.Millisecond
	statusSync := NewChainStatusSync(ChainStatus{})
	reg := prometheus.NewRegistry()
	metrics := NewMetrics(reg)
	client := &mockClient{ch: make(chan ctypes.ResultEvent, 1)}
	return NewMonitor(tolerance, client, statusSync, metrics), statusSync
}

type mockClient struct {
	ch chan ctypes.ResultEvent
}

func (m *mockClient) Start() error { return nil }

func (m *mockClient) Subscribe(ctx context.Context) (<-chan ctypes.ResultEvent, error) {
	out := make(chan ctypes.ResultEvent)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case ev := <-m.ch:
				out <- ev
			}
		}
	}()
	return out, nil
}

func TestMonitorTimerExpiration(t *testing.T) {
	tolerance := time.Millisecond
	status := NewChainStatusSync(ChainStatus{})
	reg := prometheus.NewRegistry()
	metrics := NewMetrics(reg)
	client := &mockClient{ch: make(chan ctypes.ResultEvent, 1)}
	monitor := NewMonitor(tolerance, client, status, metrics)

	ctx, cancel := context.WithCancel(context.TODO())
	defer cancel()

	go func() {
		monitor.Run(ctx)
	}()

	// Wait long enough for timer to expire
	time.Sleep(30 * time.Millisecond)

	require.False(t, status.GetStatus().Healthy)

	// gauge should be 0
	gauge, err := metrics.livenessMeter.GetMetricWith(nil)
	require.NoError(t, err)
	got := testutil.ToFloat64(gauge)
	require.Equal(t, float64(0), got)
}

func TestMonitorReceivesBlock(t *testing.T) {
	tolerance := 20 * time.Millisecond
	status := NewChainStatusSync(ChainStatus{})
	reg := prometheus.NewRegistry()
	metrics := NewMetrics(reg)
	client := &mockClient{ch: make(chan ctypes.ResultEvent, 1)}
	monitor := NewMonitor(tolerance, client, status, metrics)

	now := time.Now()
	client.ch <- coretypes.ResultEvent{
		Data: comettypes.EventDataNewBlockHeader{
			Header: comettypes.Header{
				Height: 42,
				Time:   now,
			},
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		monitor.Run(ctx)
	}()

	// Give monitor time to process
	time.Sleep(time.Millisecond)

	require.True(t, status.GetStatus().Healthy)
	require.Equal(t, uint64(42), status.GetStatus().LastHeight)
	require.Equal(t, now, status.GetStatus().LastBlockTime)

	// gauge should be 1
	gauge, err := metrics.livenessMeter.GetMetricWith(nil)
	require.NoError(t, err)
	got := testutil.ToFloat64(gauge)
	require.Equal(t, 1.0, got)
}

func TestMonitor_OnTimeout_StatusIsNotHealthy(t *testing.T) {
	monitor, status := newTestMonitor(t)

	monitor.HandleTimeout()

	require.False(t, status.GetStatus().Healthy)
}

func TestMonitor_OnBlock_StatusContainsBlockHeightAndIsHealthy(t *testing.T) {
	monitor, status := newTestMonitor(t)

	now := time.Now()
	ev := comettypes.EventDataNewBlockHeader{
		Header: comettypes.Header{
			Height: 42,
			Time:   now,
		},
	}
	monitor.HandleBlock(ev)

	require.True(t, status.GetStatus().Healthy)
	require.Equal(t, uint64(42), status.GetStatus().LastHeight)
	require.Equal(t, now, status.GetStatus().LastBlockTime)
}

func TestMonitor_MonitorTransitionsFromHealthyToFaultyAfterTimeout(t *testing.T) {
	monitor, status := newTestMonitor(t)

	now := time.Now()
	ev := comettypes.EventDataNewBlockHeader{
		Header: comettypes.Header{
			Height: 42,
			Time:   now,
		},
	}
	monitor.HandleBlock(ev)

	monitor.HandleTimeout()

	require.False(t, status.GetStatus().Healthy)
	require.Equal(t, uint64(42), status.GetStatus().LastHeight)
	require.Equal(t, now, status.GetStatus().LastBlockTime)
}
