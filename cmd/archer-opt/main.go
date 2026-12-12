package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	cfgadapter "github.com/sosalejandro/archer-opt/internal/adapters/config"
	scannerfactory "github.com/sosalejandro/archer-opt/internal/adapters/scanner"
	"github.com/sosalejandro/archer-opt/internal/adapters/tplink"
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
	flag.Parse()

	cfg, err := cfgadapter.LoadFile(*cfgPath)
	if err != nil {
		log.Fatalf("Error cargando configuracion: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Hexagonal DI wiring: OS-specific scanner adapter + TP-Link gateway injected via ports.
	gateway := tplink.NewGDPRClient(cfg.Router.URL, cfg.TimeoutDuration())
	scanner := scannerfactory.NewDefault()
	var svc ports.Reconciler = optimizer.NewService(gateway, scanner)

	if *scanOnly {
		scan, s2, s5, err := svc.ScanOnly(ctx, cfg.Scanner.Candidates2G, cfg.Scanner.Candidates5G)
		if err != nil {
			log.Fatalf("Error escaneando Wi-Fi: %v", err)
		}
		printScan(scan, s2, s5)
		return
	}

	optsFn := func() (ports.ReconcileOptions, error) {
		pwd, err := cfg.ReadPassword()
		if err != nil {
			return ports.ReconcileOptions{}, err
		}
		return cfg.ToReconcileOptions(pwd, *dryRun, *statusOnly), nil
	}

	if *watch {
		interval := cfg.WatchInterval()
		if *intervalFlag != "" {
			d, err := time.ParseDuration(*intervalFlag)
			if err != nil || d <= 0 {
				log.Fatalf("Intervalo invalido %q: %v", *intervalFlag, err)
			}
			interval = d
		}
		log.Printf("Modo watcher/poller activo: revisando cada %s (Ctrl+C para detener)", interval)
		w := optimizer.NewWatcher(svc, interval, *maxRuns, func(ev optimizer.PollEvent) {
			fmt.Printf("\n[%s] === Ciclo #%d ===\n", ev.Timestamp.Format(time.RFC3339), ev.RunNumber)
			if ev.Err != nil {
				log.Printf("ERROR en ciclo #%d: %v", ev.RunNumber, ev.Err)
				return
			}
			printReport(ev.Report, cfg)
		})
		if err := w.Run(ctx, optsFn); err != nil && err != context.Canceled {
			log.Fatalf("Watcher detenido con error: %v", err)
		}
		log.Println("Watcher detenido.")
		return
	}

	opts, err := optsFn()
	if err != nil {
		log.Fatalf("ERROR leyendo clave: %v", err)
	}
	rep, err := svc.Reconcile(ctx, opts)
	if err != nil {
		log.Fatalf("ERROR: %v", err)
	}
	printReport(rep, cfg)
}

func printScan(scan *wifi.ScanResult, s2, s5 []wifi.ChannelScore) {
	fmt.Printf("=== Escaneo Wi-Fi (%s) ===\n", runtime.GOOS)
	if scan.Current != nil {
		fmt.Printf("  Red actual: %s | Canal %d (%d MHz) | Señal %d dBm\n",
			scan.Current.Band, scan.Current.Channel, scan.Current.Width, scan.Current.Signal)
	}
	n2, n5 := 0, 0
	for _, n := range scan.Neighbors {
		if n.Band == wifi.Band2G {
			n2++
		} else if n.Band == wifi.Band5G {
			n5++
		}
	}
	fmt.Printf("  Redes vecinas detectadas: %d en 2.4 GHz, %d en 5 GHz\n", n2, n5)
	for _, n := range scan.Neighbors {
		sig := "N/A"
		if n.Signal != 0 {
			sig = fmt.Sprintf("%d dBm", n.Signal)
		}
		fmt.Printf("    - %-4s ch=%-3d width=%2dMHz rssi=%s\n", n.Band, n.Channel, n.Width, sig)
	}
	if len(s2) > 0 {
		fmt.Printf("  Puntajes 2.4 GHz (menor = mas limpio): %s\n", formatScores(s2))
	}
	if len(s5) > 0 {
		fmt.Printf("  Puntajes 5 GHz   (menor = mas limpio): %s\n", formatScores(s5))
	}
}

func printReport(rep *ports.ReconcileReport, cfg *cfgadapter.FileConfig) {
	if rep.ScanWarning != "" {
		fmt.Printf("Aviso: %s\n", rep.ScanWarning)
	}
	if rep.Scan != nil {
		s2 := wifi.Score2G(rep.Scan.Neighbors, cfg.Scanner.Candidates2G)
		s5 := wifi.Score5G(rep.Scan.Neighbors, cfg.Scanner.Candidates5G)
		printScan(rep.Scan, s2, s5)
	}
	if st := rep.CurrentState; st != nil {
		fmt.Println("\n=== Estado actual del Router ===")
		fmt.Printf("  Modelo:    %s (fw %s)\n", st.Model, st.Firmware)
		fmt.Printf("  WAN:       IP %s | GW %s | Enlace: %s\n", st.WANIP, st.WANGateway, st.WANLinkMode)
		fmt.Printf("  Wi-Fi 2.4: enabled=%v ch=%d width=%s mode=%d power=%s ATF=%v\n",
			st.WiFi2G.Enabled, st.WiFi2G.Channel, st.WiFi2G.Width, st.WiFi2G.Mode, st.WiFi2G.TxPower, st.WiFi2G.AirtimeFairness)
		fmt.Printf("  Wi-Fi 5G:  enabled=%v ch=%d width=%s mode=%d power=%s MU-MIMO=%v ATF=%v\n",
			st.WiFi5G.Enabled, st.WiFi5G.Channel, st.WiFi5G.Width, st.WiFi5G.Mode, st.WiFi5G.TxPower, st.WiFi5G.MUMIMO, st.WiFi5G.AirtimeFairness)
		fmt.Printf("  DHCP:      lease=%d min | DNS=%s, %s\n", st.DHCP.LeaseMinutes, st.DHCP.DNSPrimary, st.DHCP.DNSSecondary)
		fmt.Printf("  Red:       IGMP_Snooping=%v | HW_NAT=%v | QoS=%v\n", st.Network.IGMPSnooping, st.Network.HWNAT, st.Network.QoSEnabled)
	}
	if rep.StatusOnly {
		return
	}
	if rep.Decision2G != nil && rep.Decision2G.Switched {
		fmt.Printf("\n[Auto-2.4G] Mejor canal detectado: ch %d (score %.2f vs actual ch %d score %.2f)\n",
			rep.Decision2G.ChosenChannel, rep.Decision2G.BestScore, rep.Decision2G.CurrentChannel, rep.Decision2G.CurrentScore)
	}
	if rep.Decision5G != nil && rep.Decision5G.Switched {
		fmt.Printf("[Auto-5G]   Mejor canal detectado: ch %d (score %.2f vs actual ch %d score %.2f)\n",
			rep.Decision5G.ChosenChannel, rep.Decision5G.BestScore, rep.Decision5G.CurrentChannel, rep.Decision5G.CurrentScore)
	}

	fmt.Println("\n=== Plan de cambios ===")
	if len(rep.Planned) == 0 {
		fmt.Println("  Sin cambios necesarios: el router ya coincide con el YAML y los canales mas limpios.")
		return
	}
	for _, ch := range rep.Planned {
		if rep.DryRun {
			fmt.Printf("  [DRY-RUN] Aplicaria: %s\n", ch.Description)
		} else {
			fmt.Printf("  Aplicado: %s [OK]\n", ch.Description)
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
