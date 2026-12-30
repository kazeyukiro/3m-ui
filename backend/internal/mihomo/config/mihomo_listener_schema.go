package config

// MihomoListenerProtocols is the set of listener protocols exposed by the
// unified 3m-ui Node page. TUN, tproxy and redir stay excluded: they are
// host packet-capture endpoints, not proxy listeners a panel user shares.
// HTTP, SOCKS, mixed, tunnel and hysteria2-realm are Mihomo Alpha inbound
// types (listener/parse.go) and are included.
var MihomoListenerProtocols = []string{
	"shadowsocks",
	"snell",
	"vmess",
	"vless",
	"trojan",
	"hysteria2",
	"tuic",
	"tuic-v4",
	"tuic-v5",
	"shadowquic",
	"anytls",
	"mieru",
	"sudoku",
	"trusttunnel",
	"naive",
	"tsubasa",
	"http",
	"socks",
	"mixed",
	"tunnel",
	"hysteria2-realm",
}

func IsMihomoListenerProtocol(protocol string) bool {
	for _, p := range MihomoListenerProtocols {
		if p == protocol {
			return true
		}
	}
	return false
}
