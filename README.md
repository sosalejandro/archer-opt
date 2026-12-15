# archer-opt

Optimizador declarativo en Go para **TP-Link Archer C64**, organizado con **DDD + Arquitectura Hexagonal (Ports & Adapters)** y pruebas reales por capa.

## Arquitectura (DDD + Ports & Adapters)

```text
archer-opt/
├── cmd/archer-opt/                  # Composition root (CLI + inyección de dependencias)
├── configs/config.yaml              # Configuración declarativa del router y escáner
├── internal/
│   ├── domain/                      # Capa de Dominio (pura, sin dependencias de infra)
│   │   ├── router/                  # Aggregate State, Value Objects y política PlanChanges
│   │   └── wifi/                    # Espectro, puntuación de interferencia e histéresis
│   ├── ports/                       # Puertos Hexagonales (inbound & outbound interfaces)
│   │   ├── reconciler.go            # Puerto de entrada (driven by CLI/watch)
│   │   ├── router_gateway.go        # Puerto de salida hacia el router
│   │   └── wifi_scanner.go          # Puerto de salida hacia el escáner Wi-Fi
│   ├── application/optimizer/       # Casos de uso (ReconcileService)
│   └── adapters/                    # Adaptadores concretos
│       ├── config/                  # Adaptador YAML + lectura de clave por archivo/env
│       ├── scanner/                 # Factory por build tags (darwin / linux / windows)
│       ├── macos/                   # Adaptador macOS (system_profiler SPAirPortDataType)
│       ├── linux/                   # Adaptador Linux (nmcli dev wifi list)
│       ├── windows/                 # Adaptador Windows (netsh wlan EN/ES)
│       └── tplink/                  # Adaptador HTTP GDPR (RSA PKCS#1 v1.5 + AES-128-CBC)
└── Makefile
```

## Tests y compilación

```bash
cd ~/code/sosalejandro/archer-opt

# Ejecutar todos los tests con race detector y cobertura
make test
make test-cover
make vet

# Compilar binario en bin/archer-opt
make build
```

## Uso

```bash
# Estado actual + escaneo Wi-Fi (solo lectura)
./bin/archer-opt --status

# Simulación sin escribir en el router
./bin/archer-opt --dry-run

# Aplicar configuración del YAML + mejores canales dinámicos
./bin/archer-opt

# Modo watcher/poller continuo (revisa cada watch.interval)
./bin/archer-opt --watch

# Modo watcher con intervalo y limite de ciclos personalizado
./bin/archer-opt --watch --interval 10m --max-runs 5

# Modo monitor: registra contadores del router (uptime, WAN, clientes) en un JSONL
# para diagnosticar caidas. Registra tambien cuando el router deja de responder.
./bin/archer-opt --monitor --interval 15s --monitor-out router-monitor.jsonl

# Solo escanear redes vecinas
./bin/archer-opt --scan-only
```

## CI/CD Multi-OS

* **CI** (`.github/workflows/ci.yml`): en cada `push`/`PR` a `main`, corre `go vet`, `go test -race -cover` y compila binarios para `darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64` y `windows/amd64` (subidos como artifacts con SHA256).
* **Release** (`.github/workflows/release.yml`): al publicar un tag `v*` (ej. `git tag v1.0.0 && git push --tags`), genera automáticamente un GitHub Release con todos los binarios multi-OS y `checksums.txt`.

## Perfiles de VPN y NAT

`archer-opt` puede ajustar el router para que un VPN funcione bien sin cambiar codigo:

* `nat:` apaga UPnP y/o ALG concretos (`ftp h323 ipsec l2tp pptp rtsp sip tftp`).
* `vpn.profiles` define perfiles con `requires` (`alg_disable`, `hw_nat`, `upnp`) y `vpn.enabled` elige cuales aplicar.
* Todo es opcional: si no se declara, el router no se modifica. Valida con `--dry-run` antes de aplicar.
* Perfiles incompatibles entre si (por ejemplo `hw_nat: true` y `hw_nat: false`) se rechazan al cargar el YAML.

## Monitor de diagnostico (`--monitor`)

Cada muestra es una linea JSON con: `ok`, `error`, `uptime_ticks`, `wan_up`, contadores `in_octets`/`out_octets`,
tasas `in_bytes_per_s`/`out_bytes_per_s` calculadas entre muestras, `client_count` y `events`.
La lista de clientes solo se incluye en la primera muestra y cuando cambia.

Eventos: `reboot` (el contador de uptime bajo), `wan_down`, `wan_up`, `clients_changed`,
`router_unresponsive` (la API del router dejo de contestar) y `router_recovered`.

`uptime_ticks` no son segundos: el Archer C64 lo avanza ~60 veces por segundo; solo sirve para detectar reinicios.

## Mantenimiento del router

```yaml
maintenance:
  auto_firmware_update: false   # omitir la seccion deja el valor del router sin tocar
```
