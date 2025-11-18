package monitor

import "github.com/prometheus/client_golang/prometheus"

// NewMetrics creates a new instance the instrument set object
func NewMetrics(reg *prometheus.Registry) *Metrics {
	livenessGauge := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "network-operator",
		Subsystem: "cosmos-liveness-monitor",
		Name:      "liveness",
		Help:      "liveness tracks the liveness of the chain. If liveness is 0, it means the chain has stalled or hung up",
	}, nil)

	reg.MustRegister(livenessGauge)

	m := Metrics{
		livenessMeter: livenessGauge,
	}
	return &m
}

type Metrics struct {
	livenessMeter *prometheus.GaugeVec
}

func (m *Metrics) SetHealthy() {
	m.livenessMeter.With(nil).Set(1)
}

func (m *Metrics) SetFaulty() {
	m.livenessMeter.With(nil).Set(0)
}
