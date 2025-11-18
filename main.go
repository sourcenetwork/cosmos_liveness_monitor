package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"time"

	comethttp "github.com/cometbft/cometbft/rpc/client/http"
	ctypes "github.com/cometbft/cometbft/rpc/core/types"
	comettypes "github.com/cometbft/cometbft/types"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/spf13/cobra"
)

var (
	abciSocketPath string = "/websocket"
)

type ChainStatus struct {
	LastBlockTime time.Time
	Healthy       bool
	Height        uint64
}

type MonitorConfig struct {
	ToleranceInterval time.Duration
	CometRPCAddr      string
}

type ChainStatusSync struct {
	status ChainStatus
	sync   *sync.RWMutex
}

func NewChainStatusSync(init ChainStatus) *ChainStatusSync {
	return &ChainStatusSync{
		sync:   &sync.RWMutex{},
		status: init,
	}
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

var cmd = &cobra.Command{
	Use:   "cosmos-liveness-monitor [rpcAddr:(<protocol>://<host>:<port>)]  ",
	Short: "cosmos-liveness-monitor is a simple chain liveness monitor for Cosmos blockchains",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		toleranceSecs, err := cmd.Flags().GetInt("tolerance")
		if err != nil {
			return err
		}

		cfg := MonitorConfig{
			CometRPCAddr:      args[0],
			ToleranceInterval: time.Second * time.Duration(toleranceSecs),
		}

		status := NewChainStatusSync(ChainStatus{
			Healthy: false,
			Height:  0,
		})

		cometClient, err := comethttp.New(cfg.CometRPCAddr, abciSocketPath)
		if err != nil {
			return fmt.Errorf("comet rpc client: %w", err)
		}
		err = cometClient.Start()
		if err != nil {
			return fmt.Errorf("starting comet rpc client: %w", err)
		}

		reg := prometheus.NewRegistry()
		m, err := newMetrics(reg)

		if err != nil {
			return fmt.Errorf("initializing metrics: %v", err)
		}

		http.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{Registry: reg}))

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		ch, err := cometClient.Subscribe(ctx, "", comettypes.EventQueryNewBlockHeader.String())
		if err != nil {
			return fmt.Errorf("subscribing to chain NewBlock events: %w", err)
		}

		handlehttp(status)

		go run(ctx, ch, cfg, status, m)
		log.Printf("started api on: 0.0.0.0:8080")
		go http.ListenAndServe("0.0.0.0:8080", nil)

		<-ctx.Done()
		log.Printf("Received Interrupt: ending monitor")

		return nil
	},
}

func main() {
	cmd.Execute()
}

func init() {
	cmd.Flags().Int("tolerance", 10, "maximum number of seconds between blocks in order to report an error")
}

func run(ctx context.Context, ch <-chan ctypes.ResultEvent, cfg MonitorConfig, status *ChainStatusSync, m *metrics) error {
	timer := time.NewTimer(cfg.ToleranceInterval)
	for {
		select {
		case <-timer.C:
			st := status.GetStatus()
			st.Healthy = false
			status.SetStatus(st)
			timer.Reset(cfg.ToleranceInterval)
			m.SetFaulty()
			log.Printf("Timer expired with no new blocks")
		case result := <-ch:
			ev := result.Data.(comettypes.EventDataNewBlockHeader)
			st := ChainStatus{
				Healthy:       true,
				Height:        uint64(ev.Header.Height),
				LastBlockTime: ev.Header.Time,
			}
			m.SetHealthy()
			status.SetStatus(st)
			timer.Reset(cfg.ToleranceInterval)
			log.Printf("Block received")
		}
	}
}

func handlehttp(status *ChainStatusSync) {
	http.HandleFunc("/liveness", func(w http.ResponseWriter, r *http.Request) {
		st := status.GetStatus()
		if st.Healthy {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
}

type metrics struct {
	livenessMeter *prometheus.GaugeVec
}

func (m *metrics) SetHealthy() {
	m.livenessMeter.With(nil).Set(1)
}

func (m *metrics) SetFaulty() {
	m.livenessMeter.With(nil).Set(0)
}

// newMetrics creates a new instance the instrument set object
func newMetrics(reg *prometheus.Registry) (*metrics, error) {
	livenessGauge := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "network-operator",
		Subsystem: "cosmos-liveness-monitor",
		Name:      "liveness",
		Help:      "liveness tracks the liveness of the chain. If liveness is 0, it means the chain has stalled or hung up",
	}, nil)

	reg.MustRegister(livenessGauge)

	m := metrics{
		livenessMeter: livenessGauge,
	}
	return &m, nil
}
