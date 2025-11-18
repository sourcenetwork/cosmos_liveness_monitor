package monitor

import (
	"context"
	"log"
	"sync"
	"time"

	comettypes "github.com/cometbft/cometbft/types"
)

type ChainStatus struct {
	LastBlockTime time.Time
	Healthy       bool
	LastHeight    uint64
}

type ChainStatusSync struct {
	status ChainStatus
	sync   *sync.RWMutex
}

func NewChainStatusSync(init ChainStatus) *ChainStatusSync {
	return &ChainStatusSync{status: init, sync: &sync.RWMutex{}}
}

func (s *ChainStatusSync) SetStatus(status ChainStatus) {
	s.sync.Lock()
	defer s.sync.Unlock()
	s.status = status
}

func (s *ChainStatusSync) GetStatus() ChainStatus {
	s.sync.RLock()
	defer s.sync.RUnlock()
	return s.status
}

type Monitor struct {
	tolerance time.Duration
	client    BlockEventClient
	status    *ChainStatusSync
	metrics   *Metrics
}

func NewMonitor(tolerance time.Duration, client BlockEventClient, status *ChainStatusSync, m *Metrics) *Monitor {
	return &Monitor{
		tolerance: tolerance,
		client:    client,
		status:    status,
		metrics:   m,
	}
}

func (m *Monitor) HandleBlock(ev comettypes.EventDataNewBlockHeader) {
	st := ChainStatus{
		Healthy:       true,
		LastHeight:    uint64(ev.Header.Height),
		LastBlockTime: ev.Header.Time,
	}
	m.status.SetStatus(st)
	m.metrics.SetHealthy()
}

func (m *Monitor) HandleTimeout() {
	st := m.status.GetStatus()
	st.Healthy = false
	m.status.SetStatus(st)
	m.metrics.SetFaulty()
}

func (m *Monitor) Run(ctx context.Context) error {
	ch, err := m.client.Subscribe(ctx)
	if err != nil {
		return err
	}

	timer := time.NewTimer(m.tolerance)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			m.HandleTimeout()
			log.Printf("ERROR: Timer expired with no new blocks")
			timer.Reset(m.tolerance)
		case result := <-ch:
			ev := result.Data.(comettypes.EventDataNewBlockHeader)
			m.HandleBlock(ev)
			log.Printf("Block received")
			timer.Reset(m.tolerance)
		}
	}
}
