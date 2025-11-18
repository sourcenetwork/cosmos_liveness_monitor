package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/spf13/cobra"

	"github.com/sourcenetwork/cosmos_liveness_monitor/monitor"
)

type Config struct {
	ToleranceInterval time.Duration
	CometRPCAddr      string
	ListenPort        int
}

var cmd = &cobra.Command{
	Use:   "cosmos-liveness-monitor [rpcAddr:(<protocol>://<host>:<port>)]  ",
	Short: "cosmos-liveness-monitor is a simple chain liveness monitor for Cosmos blockchains",
	Long: `cosmos-liveness-monitor is a lightweight utility used to monitor whether a Cosmos node is receiving new block events.
	It exposes the node status through the '/liveness' http endpoint, if the node seems healthy returns 200, otherwise returns 500.

	The monitor listens to a Node's NewBlockHeader events, and tracks the amount of time elapsed between two blocks.
	If the the monitor does not a block within the given tolerance, the check fails and the /liveness endpoint returns 500.
	Furthermore, the node also exposes a Prometheus Gauge which can be used for alerting.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		toleranceSecs, err := cmd.Flags().GetInt("tolerance")
		if err != nil {
			return err
		}

		port, err := cmd.Flags().GetInt("port")
		if err != nil {
			return err
		}
		cfg := Config{
			CometRPCAddr:      args[0],
			ToleranceInterval: time.Second * time.Duration(toleranceSecs),
			ListenPort:        port,
		}

		status := monitor.NewChainStatusSync(monitor.ChainStatus{
			Healthy:    false,
			LastHeight: 0,
		})

		client, err := monitor.NewCometClient(cfg.CometRPCAddr)
		if err != nil {
			return fmt.Errorf("comet rpc client: %w", err)
		}
		if err := client.Start(); err != nil {
			return fmt.Errorf("start comet client: %w", err)
		}

		reg := prometheus.NewRegistry()
		metrics := monitor.NewMetrics(reg)

		mon := monitor.NewMonitor(cfg.ToleranceInterval, client, status, metrics)

		http.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
		monitor.HandleHTTP(status)

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()

		go mon.Run(ctx)

		addr := fmt.Sprintf("0.0.0.0:%v", port)
		log.Printf("API running: %v", addr)
		go http.ListenAndServe(addr, nil)

		<-ctx.Done()
		log.Printf("Received Interrupt: ending monitor")

		return nil
	},
}

func main() {
	cmd.Flags().Int("tolerance", 10, "maximum number of seconds between blocks")
	cmd.Flags().Int("port", 9999, "port to bind application to")
	cmd.Execute()
}
