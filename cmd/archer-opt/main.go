package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	cfgadapter "github.com/sosalejandro/archer-opt/internal/adapters/config"
	"github.com/sosalejandro/archer-opt/internal/adapters/jsonl"
	scannerfactory "github.com/sosalejandro/archer-opt/internal/adapters/scanner"
	"github.com/sosalejandro/archer-opt/internal/adapters/tplink"
	"github.com/sosalejandro/archer-opt/internal/application/monitor"
	"github.com/sosalejandro/archer-opt/internal/application/optimizer"
	"github.com/sosalejandro/archer-opt/internal/domain/wifi"
	"github.com/sosalejandro/archer-opt/internal/ports"
)

func main() {
	cfgPath := flag.String("config", "configs/config.yaml", "Ruta al archivo YAML de configuracion")
	dryRun := flag.Bool("dry-run", false, "Muestra los cambios calculados sin escribir en el router")
	statusOnly := flag.Bool("status", false, "Solo muestra el estado actual del router y el escaneo Wi-Fi")
	scanOnly := flag.Bool("scan-only", false, "Solo escanea redes Wi-Fi vecinas sin conectarse al router")
	watch := flag.Bool("watch", false, "Ejecuta monitoreo activo / poller periodico automatico")
	intervalFlag := flag.String("interval", "", "Sobrescribe watch.interval (ej. 5m, 30m, 1h)")
	maxRuns := flag.Int("max-runs", 0, "Numero maximo de ciclos en modo --watch (0 = infinito)")
	monitorMode := flag.Bool("monitor", false, "Muestrea contadores del router (uptime, WAN, clientes) a un archivo JSONL para diagnosticar caidas")
	monitorOut := flag.String("monitor-out", "archer-opt-monitor.jsonl", "Archivo JSONL de salida del modo --monitor")
	logFormat := flag.String("log-format", "text", "Formato de logs estructurados: text o json")
	logLevel := flag.String("log-level", "info", "Nivel de logs: debug, info, warn, error")
	flag.Parse()

	logger := newLogger(*logFormat, *logLevel)
	slog.SetDefault(logger)

	cfg, err := cfgadapter.LoadFile(*cfgPath)
	if err != nil {
		logger.Error("failed to load config", "path", *cfgPath, "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Hexagonal DI wiring: OS-specific scanner adapter + TP-Link gateway injected via ports.
	gateway := tplink.NewGDPRClient(cfg.Router.URL, cfg.TimeoutDuration())
	scanner := scannerfactory.NewDefault()
	var svc ports.Reconciler = optimizer.NewService(gateway, scanner)

	if *monitorMode {
		runMonitor(ctx, logger, cfg, gateway, *monitorOut, *intervalFlag, *maxRuns)
		return
	}

	if *scanOnly {
		scan, s2, s5, err := svc.ScanOnly(ctx, cfg.Scanner.Candidates2G, cfg.Scanner.Candidates5G)
		if err != nil {
			logger.Error("wifi scan failed", "os", runtime.GOOS, "err", err)
			os.Exit(1)
		}
		logScan(logger, scan, s2, s5)
		return
	}

	optsFn := func() (ports.ReconcileOptions, error) {
		pwd, err := cfg.ReadPassword()
		if err != nil {
			return ports.ReconcileOptions{}, err
		}
		return cfg.ToReconcileOptions(pwd, *dryRun, *statusOnly)
	}

	if *watch {
		interval := cfg.WatchInterval()
		if *intervalFlag != "" {
			d, err := time.ParseDuration(*intervalFlag)
			if err != nil || d <= 0 {
				logger.Error("invalid watch interval", "interval", *intervalFlag, "err", err)
				os.Exit(1)
			}
			interval = d
		}
		logger.Info("watcher started",
			"interval", interval.String(),
			"max_runs", *maxRuns,
			"os", runtime.GOOS,
			"dry_run", *dryRun,
		)
		w := optimizer.NewWatcher(svc, interval, *maxRuns, func(ev optimizer.PollEvent) {
			cycleLog := logger.With("cycle", ev.RunNumber)
			if ev.Err != nil {
				cycleLog.Error("reconcile cycle failed", "err", ev.Err)
				return
			}
			logReport(cycleLog, ev.Report, cfg)
		})
		if err := w.Run(ctx, optsFn); err != nil && err != context.Canceled {
			logger.Error("watcher terminated with error", "err", err)
			os.Exit(1)
		}
		logger.Info("watcher stopped")
		return
	}

	opts, err := optsFn()
	if err != nil {
		logger.Error("failed to read router password", "err", err)
		os.Exit(1)
	}
	rep, err := svc.Reconcile(ctx, opts)
	if err != nil {
		logger.Error("reconcile failed", "err", err)
		os.Exit(1)
	}
	logReport(logger, rep, cfg)
}

func newLogger(format, levelStr string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(strings.TrimSpace(levelStr)) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn", "warning":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lvl}
	if strings.EqualFold(strings.TrimSpace(format), "json") {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}

func logScan(logger *slog.Logger, scan *wifi.ScanResult, s2, s5 []wifi.ChannelScore) {
	n2, n5 := 0, 0
	for _, n := range scan.Neighbors {
		if n.Band == wifi.Band2G {
			n2++
		} else if n.Band == wifi.Band5G {
			n5++
		}
		logger.Debug("neighbor wifi detected",
			"band", string(n.Band),
			"channel", n.Channel,
			"width_mhz", n.Width,
			"rssi_dbm", n.Signal,
		)
	}

	attrs := []any{
		"os", runtime.GOOS,
		"neighbors_2g", n2,
		"neighbors_5g", n5,
		"scores_2g", formatScores(s2),
		"scores_5g", formatScores(s5),
	}
	if scan.Current != nil {
		attrs = append(attrs,
			"current_band", string(scan.Current.Band),
			"current_channel", scan.Current.Channel,
			"current_width_mhz", scan.Current.Width,
			"current_rssi_dbm", scan.Current.Signal,
		)
	}
	logger.Info("wifi scan complete", attrs...)
}

func logReport(logger *slog.Logger, rep *ports.ReconcileReport, cfg *cfgadapter.FileConfig) {
	if rep.ScanWarning != "" {
		logger.Warn("wifi scan degraded", "reason", rep.ScanWarning)
	}
	if rep.Scan != nil {
		s2 := wifi.Score2G(rep.Scan.Neighbors, cfg.Scanner.Candidates2G)
		s5 := wifi.Score5G(rep.Scan.Neighbors, cfg.Scanner.Candidates5G)
		logScan(logger, rep.Scan, s2, s5)
	}
	if st := rep.CurrentState; st != nil {
		logger.Info("router state",
			"model", st.Model,
			"firmware", st.Firmware,
			"wan_ip", st.WANIP,
			"wan_gateway", st.WANGateway,
			"wan_link", st.WANLinkMode.String(),
			"wifi_2g_ch", st.WiFi2G.Channel,
			"wifi_2g_width", st.WiFi2G.Width.String(),
			"wifi_2g_atf", st.WiFi2G.AirtimeFairness,
			"wifi_5g_ch", st.WiFi5G.Channel,
			"wifi_5g_width", st.WiFi5G.Width.String(),
			"wifi_5g_mumimo", st.WiFi5G.MUMIMO,
			"wifi_5g_atf", st.WiFi5G.AirtimeFairness,
			"dhcp_lease_min", st.DHCP.LeaseMinutes,
			"igmp_snooping", st.Network.IGMPSnooping,
			"hw_nat", st.Network.HWNAT,
			"qos", st.Network.QoSEnabled,
			"upnp", st.NAT.UPnP,
			"alg_enabled", st.NAT.EnabledALGs(),
			"auto_update", st.AutoUpdate,
		)
	}
	if rep.StatusOnly {
		return
	}
	if rep.Decision2G != nil && rep.Decision2G.Switched {
		logger.Info("auto channel decision",
			"band", "2.4GHz",
			"from_channel", rep.Decision2G.CurrentChannel,
			"to_channel", rep.Decision2G.ChosenChannel,
			"from_score", rep.Decision2G.CurrentScore,
			"to_score", rep.Decision2G.BestScore,
		)
	}
	if rep.Decision5G != nil && rep.Decision5G.Switched {
		logger.Info("auto channel decision",
			"band", "5GHz",
			"from_channel", rep.Decision5G.CurrentChannel,
			"to_channel", rep.Decision5G.ChosenChannel,
			"from_score", rep.Decision5G.CurrentScore,
			"to_score", rep.Decision5G.BestScore,
		)
	}

	if len(rep.Planned) == 0 {
		logger.Info("reconcile complete", "changes", 0, "status", "in_sync")
		return
	}
	for _, ch := range rep.Planned {
		if rep.DryRun {
			logger.Info("planned change", "dry_run", true, "kind", string(ch.Kind), "detail", ch.Description)
		} else {
			logger.Info("applied change", "kind", string(ch.Kind), "detail", ch.Description)
		}
	}
}

func formatScores(scores []wifi.ChannelScore) string {
	parts := make([]string, len(scores))
	for i, s := range scores {
		parts[i] = fmt.Sprintf("ch%d=%.2f", s.Channel, s.Score)
	}
	return strings.Join(parts, ", ")
}

const defaultMonitorInterval = 15 * time.Second

// runMonitor samples the router until interrupted (or maxRuns samples) and appends JSONL records to outPath.
func runMonitor(ctx context.Context, logger *slog.Logger, cfg *cfgadapter.FileConfig, gw ports.TelemetryGateway, outPath, intervalStr string, maxRuns int) {
	interval := defaultMonitorInterval
	if intervalStr != "" {
		d, err := time.ParseDuration(intervalStr)
		if err != nil || d <= 0 {
			logger.Error("invalid monitor interval", "interval", intervalStr, "err", err)
			os.Exit(1)
		}
		interval = d
	}
	pwd, err := cfg.ReadPassword()
	if err != nil {
		logger.Error("failed to read router password", "err", err)
		os.Exit(1)
	}
	sink, err := jsonl.NewSink(outPath)
	if err != nil {
		logger.Error("failed to open monitor output", "path", outPath, "err", err)
		os.Exit(1)
	}
	defer sink.Close()
	logger.Info("monitor started", "interval", interval.String(), "out", outPath, "max_runs", maxRuns)
	if err := monitor.NewService(gw, sink, pwd).Run(ctx, interval, maxRuns); err != nil {
		logger.Error("monitor terminated with error", "err", err)
		os.Exit(1)
	}
	logger.Info("monitor stopped")
}
