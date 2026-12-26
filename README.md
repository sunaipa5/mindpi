# MinDPI

Minimal userspace SOCKS5 and HTTP anti-DPI proxy written in Go. Multiplexes both protocols on a single TCP port using first-byte sniffing (`Peek(1)`) and wraps outbound connections with stream-level evasion strategies.

No root privileges, raw sockets, or kernel drivers required.

```text
 /░░░░░    /░░░    /░ /░    /░░░     /░░░░    /░░░
│ ▒ ▒ ▒   │/_▒/   │ ▒▒ ▒   │-▒_/▒   │_▒ /▒   │/_▒/
│ ▓ ▓ ▓    │ ▓    │ ▓│▓▓   │ ▓│ ▓   │ ▓▓▓/    │ ▓
│ █ █ █    /███   │ █│ █   │ ███/   │ █_/     /███
│//////   │/__/   │//│//   │/__/    │//      │/__/

Minimal SOCKS5/HTTP anti-DPI proxy v1.0.0

Usage:
  mindpi [options]

Options:
  -c, -config <path>     Path to JSON configuration file (optional)
  -l, -listen <addr>     Listen address, overrides config (e.g. 127.0.0.1:9050, 0.0.0.0:9050)
  -p, -port <port>       Listen port, keeps configured host (1-65535)
  -s, -strategy <type>   Strategy type, overrides config (none, frag, split, snifrag, chain)
  -getdefault            Print default configuration as JSON and exit
  -h, -help              Show this help message and exit

Examples:
  mindpi
  mindpi -s snifrag
  mindpi -p 9050
  mindpi -l 0.0.0.0:9050
  mindpi -c config.json -s split -p 9050
  mindpi -getdefault > config.json
```

## Installation

### Pre-compiled Downloads

Download from the [Releases](https://github.com/sunaipa5/mindpi/releases) page:

| OS          | Architecture            | Package Format  | Target Distributions            | File Name                              |
| ----------- | ----------------------- | --------------- | ------------------------------- | -------------------------------------- |
| **Linux**   | `amd64` / `arm64`       | RPM Package     | Fedora, RHEL, CentOS, openSUSE  | `mindpi_<version>_linux_<arch>.rpm`    |
| **Linux**   | `amd64` / `arm64`       | DEB Package     | Ubuntu, Debian, Pop!_OS, Mint   | `mindpi_<version>_linux_<arch>.deb`    |
| **Linux**   | `amd64` / `arm64`       | APK Package     | Alpine Linux                    | `mindpi_<version>_linux_<arch>.apk`    |
| **Linux**   | `amd64` / `arm64`       | Tarball Archive | Arch Linux, Void, Generic Linux | `mindpi_<version>_linux_<arch>.tar.gz` |
| **macOS**   | Apple Silicon (`arm64`) | Tarball Archive | macOS                           | `mindpi_<version>_darwin_arm64.tar.gz` |
| **macOS**   | Intel (`amd64`)         | Tarball Archive | macOS                           | `mindpi_<version>_darwin_amd64.tar.gz` |
| **Windows** | `amd64`                 | ZIP Archive     | Windows                         | `mindpi_<version>_windows_amd64.zip`   |

### Via Go Install

```sh
go install [github.com/sunaipa5/mindpi/cmd/mindpi@latest](https://github.com/sunaipa5/mindpi/cmd/mindpi@latest)
```

Ensure `$GOPATH/bin` or `$(go env GOPATH)/bin` is in your `PATH`.

## Build

Requires Go 1.27+.

```sh
git clone [https://github.com/sunaipa5/mindpi.git](https://github.com/sunaipa5/mindpi.git)
cd mindpi
go build -o bin/mindpi ./cmd/mindpi
```

## Usage

```sh
mindpi [options]
```

If `-c` / `-config` is omitted, `mindpi` does not look for `config.json` on disk; it logs that no config file was given and starts with built-in defaults.

Precedence is: **built-in defaults → config file (`-c`) → CLI flags (`-l`, `-p`, `-s`)**. CLI flags override only the corresponding field in memory and never modify the file on disk.

### Flags

| Flag                     | Description                                                                                 |
| ------------------------ | ------------------------------------------------------------------------------------------- |
| `-c`, `-config <path>`   | Path to a JSON configuration file (optional)                                                |
| `-l`, `-listen <addr>`   | Override listen address (e.g. `127.0.0.1:9050`, `0.0.0.0:9050`)                             |
| `-p`, `-port <port>`     | Override listen port (`1`–`65535`), keeping the configured host                             |
| `-s`, `-strategy <type>` | Override `strategy.type` (`none`, `frag`, `split`, `snifrag`, `chain`), keeping sub-options |
| `-getdefault`            | Print the full default configuration as JSON and exit                                       |
| `-h`, `-help`            | Show help and exit                                                                          |

`-l`/`-listen` and `-p`/`-port` cannot be used together.

Passing `-s chain` without a config file fails because the built-in default `strategy.chain` list is empty; use it with `-c` pointing to a config that defines `strategy.chain`.

### Examples

```sh
# Start with built-in defaults on 127.0.0.1:1080 (frag)
mindpi

# Switch strategy without a config file
mindpi -s snifrag

# Keep default host, change port
mindpi -p 9050

# Listen on all interfaces
mindpi -l 0.0.0.0:9050

# Dump defaults to a file and run with it
mindpi -getdefault > config.json
mindpi -c config.json

# Override port or active strategy from a config file
mindpi -c config.json -p 9050
mindpi -c config.json -s chain
```

## Configuration

Output from `mindpi -getdefault`:

```json
{
  "listen": "127.0.0.1:1080",
  "strategy": {
    "type": "frag",
    "frag": {
      "min": 1,
      "max": 1,
      "delay_ms": 2,
      "budget": 1024
    },
    "split": {
      "positions": [2],
      "delay_ms": 0
    },
    "snifrag": {
      "delay_ms": 0,
      "fallback_pos": 0
    },
    "chain": []
  },
  "dns": {
    "mode": "system",
    "timeout_ms": 5000,
    "doh": {
      "url": "[https://dns.quad9.net/dns-query](https://dns.quad9.net/dns-query)",
      "sni": "dns.quad9.net",
      "bootstrap_ip": "9.9.9.9"
    },
    "dot": {
      "addr": "9.9.9.9:853",
      "sni": "dns.quad9.net",
      "bootstrap_ip": "9.9.9.9"
    },
    "plain": {
      "server": "9.9.9.9:53"
    }
  }
}
```

Any omitted field falls back to its default value.

## Strategies

All strategies live under `internal/strategy` and implement `Apply(net.Conn) net.Conn`.

| Type      | Behavior                                                                                                                        | Fields                             |
| --------- | ------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------- |
| `none`    | Passes connections through unchanged.                                                                                           | —                                  |
| `frag`    | Splits the first `budget` outbound bytes into random segments of `min`–`max` bytes with `delay_ms` between writes.              | `min`, `max`, `delay_ms`, `budget` |
| `split`   | Splits the outbound stream at fixed byte offsets with optional delay.                                                           | `positions`, `delay_ms`            |
| `snifrag` | Parses the first TLS `ClientHello` and splits it at the midpoint of the SNI hostname. Uses `fallback_pos` if no SNI is present. | `delay_ms`, `fallback_pos`         |
| `chain`   | Applies multiple strategies in order. Nested chains are rejected.                                                               | `chain`                            |

All strategy blocks and `chain` can coexist in the same config file; `strategy.type` (or `-s`) selects which one is active.

Example chain configuration:

```json
"strategy": {
  "type": "chain",
  "chain": ["snifrag", "split"],
  "snifrag": {
    "delay_ms": 1,
    "fallback_pos": 2
  },
  "split": {
    "positions": [2],
    "delay_ms": 1
  }
}
```

Order matters in `chain`: keep `snifrag` before `frag` or `split` so it receives the intact `ClientHello` on the first write and can locate the SNI bounds.

## DNS

| Mode     | Description                                          | Default upstream                              |
| -------- | ---------------------------------------------------- | --------------------------------------------- |
| `system` | Uses the OS resolver.                                | System default                                |
| `doh`    | DNS over HTTPS.                                      | `https://dns.quad9.net/dns-query` (`9.9.9.9`) |
| `dot`    | DNS over TLS.                                        | `9.9.9.9:853`                                 |
| `plain`  | Direct UDP DNS queries with `crypto/rand` query IDs. | `9.9.9.9:53`                                  |

If your ISP intercepts or poisons plain DNS, set `dns.mode` to `doh` or `dot`.

## Layout

```text
cmd/mindpi/         CLI entry point and flags
internal/config/    JSON config loading and defaults
internal/dns/       system, DoH, DoT, and plain UDP resolvers
internal/strategy/  Strategy interface, TLS SNI parser, and implementations
internal/dialer/    Outbound dialer wired with resolver and strategy
internal/proxy/     Single-port listener, SOCKS5/HTTP handlers, stream piping
configs/            Example config file
```

## Limitations

Because `mindpi` works purely in userspace on `net.Conn`, packet-level evasion techniques that need raw sockets, `NFQUEUE`, eBPF, or WinDivert (such as `disorder`, low-TTL `fake` packets, `seqovl`, or bad checksums) are out of scope.

The built-in `frag` default (`min: 1`, `max: 1`, `delay_ms: 2`, `budget: 1024`) emits 1-byte writes and adds ~2 seconds of delay on the first kilobyte. For regular browsing, run with `-s snifrag`, `-s split`, or a wider `frag` range.

## License

This project is licensed under the [MIT License](LICENSE).
