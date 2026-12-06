// Command api-gateway is the single public entry point: it serves the SPA and
// proxies /api/v1/* to internal services.
package main

import (
	"log"

	"github.com/trezutil/trezutil/internal/gateway"
	"github.com/trezutil/trezutil/packages/auth"
	"github.com/trezutil/trezutil/packages/common"
)

func main() {
	logger := common.Logger("api-gateway")
	cfg := gateway.LoadConfig()
	if err := cfg.Validate(auth.Strict()); err != nil {
		log.Fatalf("api-gateway: %v", err)
	}
	gw := gateway.New(cfg, logger)
	if auth.Strict() && common.TrustedProxyHops() == 0 {
		// Behind the host's reverse proxy every visitor then has the proxy's address, so per-address limits would
		// throttle everyone together. Expected only when the gateway is exposed to the internet directly.
		logger.Warn().Msg("TRUSTED_PROXY_HOPS is 0: client addresses come from the TCP peer; set it to the number of proxies in front of this gateway")
	}

	srv := common.NewServer(cfg.Addr, gw.Handler())
	// Proxied responses (e.g. search) may take longer than the default write timeout.
	srv.WriteTimeout = cfg.UpstreamTimeout + 5e9
	if err := common.Run(srv, logger, "api-gateway"); err != nil {
		log.Fatalf("api-gateway: %v", err)
	}
}
