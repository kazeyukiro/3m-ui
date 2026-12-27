package migration

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ParsedOutbound is an Xray outbound or routing balancer translated into a
// Mihomo proxy or proxy-group entry, together with conversion notes.
type ParsedOutbound struct {
	Name      string   `json:"name"`
	Kind      string   `json:"kind"` // "proxy" or "group"
	Type      string   `json:"type"` // Mihomo type: ss, vless, load-balance, ...
	Config    string   `json:"config,omitempty"`
	Proxies   []string `json:"proxies,omitempty"`
	Notes     []string `json:"notes,omitempty"`
	SourceTag string   `json:"source_tag,omitempty"`
}

type xrayConfigFile struct {
	Inbounds  []map[string]interface{} `json:"inbounds"`
	Outbounds []map[string]interface{} `json:"outbounds"`
	Routing   struct {
		Rules          []map[string]interface{} `json:"rules"`
		Balancers      []map[string]interface{} `json:"balancers"`
		DomainStrategy string                   `json:"domainStrategy"`
	} `json:"routing"`
}

func looksLikeXrayConfig(raw []byte) bool {
	s := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(s, "{") || !strings.Contains(s, "\"inbounds\"") && !strings.Contains(s, "\"outbounds\"") {
		return false
	}
	var probe map[string]interface{}
	if json.Unmarshal(raw, &probe) != nil {
		return false
	}
	_, hasIn := probe["inbounds"]
	_, hasOut := probe["outbounds"]
	return hasIn || hasOut
}

// enrichFromXraySettings reads 3x-ui's xrayTemplateConfig from settings and
// merges its outbounds, balancers and routing rules into the snapshot.
func enrichFromXraySettings(db *sql.DB, s schema, snap *Snapshot) {
	if !s.has("settings", "key", "value") || db == nil || snap == nil {
		return
	}
	rows, err := queryRows(db, `SELECT key, value FROM settings`)
	if err != nil {
		return
	}
	for _, row := range rows {
		if !strings.EqualFold(strings.TrimSpace(str(row["key"])), "xrayTemplateConfig") {
			continue
		}
		var doc xrayConfigFile
		if err := json.Unmarshal([]byte(str(row["value"])), &doc); err != nil {
			snap.ConversionLog = append(snap.ConversionLog, "WARN xrayTemplateConfig is not valid JSON: "+err.Error())
			snap.Warnings = append(snap.Warnings, "xrayTemplateConfig could not be parsed; outbounds and routing rules were skipped")
			return
		}
		snap.ConversionLog = append(snap.ConversionLog, "source: embedded xrayTemplateConfig")
		snap.mergeXrayOutboundsAndRules(doc, "xrayTemplateConfig")
		return
	}
	snap.ConversionLog = append(snap.ConversionLog, "NOTE database has no xrayTemplateConfig; default direct/blocked template assumed")
}

// parseXrayConfig converts a standalone Xray config.json into a Snapshot.
func parseXrayConfig(raw []byte) (*Snapshot, error) {
	var doc xrayConfigFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse Xray config.json: %w", err)
	}
	snap := &Snapshot{Source: SourceXray, Tables: []string{"config.json"}}
	logf := func(format string, args ...interface{}) {
		snap.ConversionLog = append(snap.ConversionLog, fmt.Sprintf(format, args...))
	}
	logf("source: Xray config.json; inbounds=%d outbounds=%d balancers=%d routing_rules=%d",
		len(doc.Inbounds), len(doc.Outbounds), len(doc.Routing.Balancers), len(doc.Routing.Rules))

	userIndexByRef := make(map[string]int)
	conflictSeen := make(map[string]bool)
	for idx, row := range doc.Inbounds {
		id := int64(idx + 1)
		srcProto := strings.ToLower(strings.TrimSpace(str(row["protocol"])))
		proto, supported := protocolMap(srcProto)
		tag := str(row["tag"])
		name := firstNonEmpty(str(row["remark"]), tag, fmt.Sprintf("inbound-%d-%s", id, srcProto))
		port := xrayPortString(row["port"])
		if !supported {
			msg := fmt.Sprintf("inbound %q (%s): protocol %q has no Mihomo listener equivalent", name, port, srcProto)
			snap.Skipped = append(snap.Skipped, msg)
			logf("SKIP %s", msg)
			continue
		}
		if port == "" {
			msg := fmt.Sprintf("inbound %q (%s): source has no usable single port", name, srcProto)
			snap.Skipped = append(snap.Skipped, msg)
			logf("SKIP %s", msg)
			continue
		}
		settings := xrayMap(row["settings"])
		stream := xrayMap(row["streamSettings"])
		cfg, notes := xuiStreamConfig(proto, srcProto, stream, settings)
		encoded, err := encodeConfig(cfg, proto == "naive")
		if err != nil {
			notes = append(notes, "listener config could not be encoded: "+err.Error())
			encoded = ""
		}
		node := Node{
			Ref:            fmt.Sprintf("inbound:%d", id),
			Name:           name,
			Protocol:       proto,
			Port:           port,
			Listen:         xuiListen(str(row["listen"])),
			Config:         encoded,
			SourceProtocol: srcProto,
			Notes:          notes,
		}
		snap.Nodes = append(snap.Nodes, node)
		logf("INBOUND %q -> %s listener port=%s", name, proto, port)
		for _, note := range notes {
			logf("  NOTE %q: %s", name, note)
		}
		for _, c := range decodeArray(settings["clients"]) {
			u := xuiClient(c, srcProto, port, nil)
			if u.Ref == "" {
				continue
			}
			if i, ok := userIndexByRef[u.Ref]; ok {
				if conflict := mergeXUIClient(&snap.Users[i], u); conflict != "" && !conflictSeen[u.Ref] {
					conflictSeen[u.Ref] = true
					logf("  NOTE user %q: %s", u.Username, conflict)
				}
			} else {
				userIndexByRef[u.Ref] = len(snap.Users)
				snap.Users = append(snap.Users, u)
			}
			snap.Bindings = append(snap.Bindings, Binding{UserRef: u.Ref, NodeRef: node.Ref})
			logf("  USER %q bound to %q", u.Username, name)
		}
	}

	snap.mergeXrayOutboundsAndRules(doc, "config.json")
	if len(snap.Users) == 0 && len(snap.Nodes) == 0 && len(snap.Outbounds) == 0 && len(snap.Routing) == 0 {
		return nil, fmt.Errorf("Xray config.json contains no importable inbounds, outbounds or routing rules")
	}
	return snap, nil
}

func (snap *Snapshot) mergeXrayOutboundsAndRules(doc xrayConfigFile, origin string) {
	logf := func(format string, args ...interface{}) {
		snap.ConversionLog = append(snap.ConversionLog, fmt.Sprintf(format, args...))
	}
	seenOutbound := make(map[string]bool, len(snap.Outbounds))
	for _, ob := range snap.Outbounds {
		seenOutbound[ob.Name] = true
	}
	targetAlias := map[string]string{
		"direct": "DIRECT", "freedom": "DIRECT",
		"block": "REJECT", "blocked": "REJECT", "blackhole": "REJECT", "reject": "REJECT",
	}
	for _, ob := range doc.Outbounds {
		proto := strings.ToLower(strings.TrimSpace(str(ob["protocol"])))
		tag := str(ob["tag"])
		switch proto {
		case "freedom":
			if tag != "" {
				targetAlias[tag] = "DIRECT"
			}
		case "blackhole":
			if tag != "" {
				targetAlias[tag] = "REJECT"
			}
		}
	}

	knownTargets := map[string]bool{"DIRECT": true, "REJECT": true, "REJECT-DROP": true, "PASS": true, "COMPATIBLE": true, "GLOBAL": true}
	for _, ob := range doc.Outbounds {
		out, ok, notes := convertXrayOutbound(ob)
		if !ok {
			msg := fmt.Sprintf("outbound %q (%s, origin=%s): %s", out.Name, out.SourceTag, origin, strings.Join(notes, "; "))
			snap.Skipped = append(snap.Skipped, msg)
			logf("SKIP %s", msg)
			continue
		}
		if seenOutbound[out.Name] {
			msg := fmt.Sprintf("outbound %q duplicated an earlier tag and was skipped", out.Name)
			snap.Skipped = append(snap.Skipped, msg)
			logf("SKIP %s", msg)
			continue
		}
		seenOutbound[out.Name] = true
		snap.Outbounds = append(snap.Outbounds, out)
		knownTargets[out.Name] = true
		logf("OUTBOUND %q -> %s %s (origin=%s)", out.Name, out.Kind, out.Type, origin)
		for _, note := range notes {
			logf("  NOTE %q: %s", out.Name, note)
		}
	}
	for _, tag := range targetAlias {
		knownTargets[tag] = true
	}

	for _, b := range doc.Routing.Balancers {
		tag := str(b["tag"])
		if tag == "" {
			continue
		}
		if seenOutbound[tag] {
			msg := fmt.Sprintf("balancer %q name collides with an outbound/group and was skipped", tag)
			snap.Skipped = append(snap.Skipped, msg)
			logf("SKIP %s", msg)
			continue
		}
		selectors := decodeStringArray(b["selector"])
		if len(selectors) == 0 {
			logf("SKIP balancer %q: empty selector", tag)
			continue
		}
		members := make([]string, 0)
		for _, ob := range snap.Outbounds {
			for _, sel := range selectors {
				if strings.HasPrefix(ob.Name, sel) && !containsString(members, ob.Name) {
					members = append(members, ob.Name)
				}
			}
		}
		if len(members) == 0 {
			msg := fmt.Sprintf("balancer %q matched no imported outbounds", tag)
			snap.Skipped = append(snap.Skipped, msg)
			logf("SKIP %s", msg)
			continue
		}
		typ := "load-balance"
		notes := []string{}
		strategy := ""
		if st := nestedObject(b, "strategy"); st != nil {
			strategy = nestedString(st, "type")
		}
		switch strategy {
		case "random", "leastPing":
			typ = "url-test"
		case "leastLoad":
			notes = append(notes, fmt.Sprintf("balancer strategy %q approximated with load-balance", strategy))
		case "roundRobin":
			notes = append(notes, "balancer strategy roundRobin approximated with load-balance")
		}
		if strategy != "" {
			logf("BALANCER %q strategy=%s -> group type %s", tag, strategy, typ)
		}
		out := ParsedOutbound{Name: tag, Kind: "group", Type: typ, Proxies: members, SourceTag: "balancer", Notes: notes}
		snap.Outbounds = append(snap.Outbounds, out)
		seenOutbound[tag] = true
		knownTargets[tag] = true
		logf("OUTBOUND balancer %q -> group %s members=%v", tag, typ, members)
	}

	seenRule := make(map[string]bool, len(snap.Routing))
	for _, r := range snap.Routing {
		seenRule[r] = true
	}
	for _, rule := range doc.Routing.Rules {
		target := firstNonEmpty(str(rule["outboundTag"]), str(rule["balancerTag"]))
		if alias, ok := targetAlias[target]; ok {
			target = alias
		}
		lines, notes := convertXrayRule(rule, target)
		if len(lines) == 0 {
			if len(notes) > 0 {
				msg := fmt.Sprintf("routing rule (%s): %s", origin, strings.Join(notes, "; "))
				snap.Skipped = append(snap.Skipped, msg)
				logf("SKIP %s", msg)
			}
			continue
		}
		if target != "" && !knownTargets[target] {
			msg := fmt.Sprintf("routing rule target %q is not an imported outbound/group (kept rule for manual review)", target)
			snap.Warnings = append(snap.Warnings, msg)
			logf("WARN %s", msg)
		}
		for _, line := range lines {
			if !seenRule[line] {
				seenRule[line] = true
				snap.Routing = append(snap.Routing, line)
			}
			logf("RULE %s", line)
		}
		for _, note := range notes {
			logf("  NOTE %s", note)
		}
	}
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func xrayPortString(v interface{}) string {
	switch x := v.(type) {
	case float64:
		if x >= 1 && x <= 65535 {
			return strconv.Itoa(int(x))
		}
	case string:
		s := strings.TrimSpace(x)
		if strings.Contains(s, "-") || strings.Contains(s, ",") {
			return ""
		}
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= 65535 {
			return s
		}
	}
	return ""
}

func convertXrayOutbound(ob map[string]interface{}) (ParsedOutbound, bool, []string) {
	srcType := strings.ToLower(strings.TrimSpace(str(ob["protocol"])))
	tag := firstNonEmpty(str(ob["tag"]), str(ob["name"]), "unnamed")
	out := ParsedOutbound{Name: tag, SourceTag: srcType}
	settings := xrayMap(ob["settings"])
	stream := xrayMap(ob["streamSettings"])

	switch srcType {
	case "freedom", "blackhole", "dns", "loopback", "dokodemo-door", "vpn":
		return out, false, []string{"Xray built-in outbound maps to a Mihomo policy (DIRECT/REJECT); imported as policy, not a proxy"}
	}
	mihomoType, ok := outboundTypeMap(srcType)
	if !ok {
		return out, false, []string{"unsupported Xray outbound protocol"}
	}
	proxy := map[string]interface{}{"name": tag, "type": mihomoType}
	var notes []string

	switch srcType {
	case "vless", "vmess", "trojan":
		proxy["server"] = firstOutboundServer(settings)
		proxy["port"] = firstOutboundPort(settings)
		if u := firstReceiverString(settings, "id"); u != "" {
			proxy["uuid"] = u
		}
		if srcType == "trojan" {
			proxy["password"] = firstReceiverString(settings, "password")
			delete(proxy, "uuid")
		}
		if flow := firstReceiverString(settings, "flow"); flow != "" {
			proxy["flow"] = flow
		}
		if srcType == "vmess" {
			cipher := strings.ToLower(firstNonEmpty(firstReceiverString(settings, "security"), "auto"))
			if cipher == "zero" {
				cipher = "none"
			}
			proxy["cipher"] = cipher
			// Mihomo's vmess schema requires an explicit alterId field; Xray
			// defaults it to 0 when omitted from the user object.
			if aid := firstReceiverValue(settings, "alterId", "alter-id"); aid != nil {
				proxy["alterId"] = int(integer(aid))
			} else {
				proxy["alterId"] = 0
			}
		}
	case "shadowsocks", "ss":
		proxy["server"] = firstOutboundServer(settings)
		proxy["port"] = firstOutboundPort(settings)
		proxy["cipher"] = firstReceiverString(settings, "method", "cipher")
		proxy["password"] = firstReceiverString(settings, "password")
	case "socks", "http":
		proxy["server"] = firstOutboundServer(settings)
		proxy["port"] = firstOutboundPort(settings)
		if u := firstReceiverString(settings, "user", "username"); u != "" {
			proxy["username"] = u
		}
		if p := firstReceiverString(settings, "pass", "password"); p != "" {
			proxy["password"] = p
		}
	case "wireguard":
		peers := decodeArray(settings["peers"])
		epHost, epPort := "", interface{}(nil)
		if len(peers) > 0 {
			if h, p, ok := splitHostPort(str(peers[0]["endpoint"])); ok {
				epHost, epPort = h, p
			}
		}
		proxy["server"] = epHost
		proxy["port"] = epPort
		proxy["private-key"] = str(settings["secretKey"])
		if addr := decodeStringArray(settings["address"]); len(addr) > 0 {
			proxy["ip"] = strings.Split(addr[0], "/")[0]
		}
		if len(peers) > 0 {
			proxy["public-key"] = str(peers[0]["publicKey"])
		}
		notes = append(notes, "WireGuard outbound translated from Xray peers[0]; verify reserved/MTU before enabling")
	case "hysteria2":
		proxy["server"] = str(settings["address"])
		proxy["port"] = firstNonNil(settings["port"], settings["serverPort"])
		proxy["password"] = str(settings["password"])
	}

	network := strings.ToLower(str(stream["network"]))
	switch network {
	case "ws", "websocket":
		proxy["network"] = "ws"
		if ws := nestedObject(stream, "wsSettings"); ws != nil {
			opts := map[string]interface{}{}
			if path := str(ws["path"]); path != "" {
				opts["path"] = path
			}
			headers := map[string]interface{}{}
			if host := str(ws["host"]); host != "" {
				headers["Host"] = host
			}
			for k, v := range decodeMap(ws["headers"]) {
				headers[k] = v
			}
			if len(headers) > 0 {
				opts["headers"] = headers
			}
			if len(opts) > 0 {
				proxy["ws-opts"] = opts
			}
		}
	case "grpc", "gun":
		proxy["network"] = "grpc"
		if grpc := nestedObject(stream, "grpcSettings"); grpc != nil {
			if svc := str(grpc["serviceName"]); svc != "" {
				proxy["grpc-opts"] = map[string]interface{}{"grpc-service-name": svc}
			}
		}
	case "splithttp", "xhttp":
		proxy["network"] = "xhttp"
		if xh := nestedObject(stream, "xhttpSettings"); xh != nil {
			opts := map[string]interface{}{}
			if p := str(xh["path"]); p != "" {
				opts["path"] = p
			}
			if host := str(xh["host"]); host != "" {
				opts["host"] = host
			}
			if mode := str(xh["mode"]); mode != "" {
				opts["mode"] = mode
			}
			if len(opts) > 0 {
				proxy["xhttp-opts"] = opts
			}
		}
	case "tcp", "":
	default:
		notes = append(notes, fmt.Sprintf("stream network %q was not translated", network))
	}

	switch sec := strings.ToLower(str(stream["security"])); sec {
	case "tls":
		proxy["tls"] = true
		if tls := nestedObject(stream, "tlsSettings"); tls != nil {
			if sni := firstNonEmpty(str(tls["serverName"]), str(tls["servername"])); sni != "" {
				proxy["servername"] = sni
			}
			if alpn := decodeStringArray(tls["alpn"]); len(alpn) > 0 {
				proxy["alpn"] = alpn
			}
			if fp := str(tls["fingerprint"]); fp != "" {
				proxy["client-fingerprint"] = fp
			}
		}
	case "reality":
		proxy["tls"] = true
		if rt := nestedObject(stream, "realitySettings"); rt != nil {
			ro := map[string]interface{}{}
			if sni := firstNonEmpty(str(rt["serverName"]), str(rt["servername"])); sni != "" {
				proxy["servername"] = sni
			}
			if pbk := str(rt["publicKey"]); pbk != "" {
				ro["public-key"] = pbk
			}
			if sid := str(rt["shortId"]); sid != "" {
				ro["short-id"] = sid
			}
			if len(ro) > 0 {
				proxy["reality-opts"] = ro
			}
			if fp := str(rt["fingerprint"]); fp != "" {
				proxy["client-fingerprint"] = fp
			}
		}
	case "xtls":
		notes = append(notes, "legacy xtls security approximated as tls; verify flow/client compatibility")
		proxy["tls"] = true
	}

	if str(proxy["server"]) == "" || portValue(proxy["port"]) == nil {
		return out, false, []string{"outbound has no usable server address and port"}
	}
	raw, err := json.Marshal(proxy)
	if err != nil {
		return out, false, []string{"could not encode proxy: " + err.Error()}
	}
	out.Kind = "proxy"
	out.Type = mihomoType
	out.Config = string(raw)
	out.Notes = notes
	return out, true, notes
}

func firstNonNil(vals ...interface{}) interface{} {
	for _, v := range vals {
		if v != nil && str(v) != "" {
			return v
		}
	}
	return nil
}

func decodeMap(v interface{}) map[string]interface{} { return xrayMap(v) }

func xrayMap(v interface{}) map[string]interface{} {
	if m, ok := v.(map[string]interface{}); ok {
		return m
	}
	return decodeObject(v)
}

func splitHostPort(endpoint string) (string, interface{}, bool) {
	idx := strings.LastIndex(endpoint, ":")
	if idx <= 0 || idx == len(endpoint)-1 {
		return "", nil, false
	}
	h := strings.Trim(endpoint[:idx], "[]")
	p := portValue(endpoint[idx+1:])
	return h, p, p != nil
}

func outboundTypeMap(src string) (string, bool) {
	switch src {
	case "vless":
		return "vless", true
	case "vmess":
		return "vmess", true
	case "trojan":
		return "trojan", true
	case "shadowsocks", "ss":
		return "ss", true
	case "socks":
		return "socks5", true
	case "http":
		return "http", true
	case "wireguard":
		return "wireguard", true
	case "hysteria2", "hy2":
		return "hysteria2", true
	case "tuic":
		return "tuic", true
	default:
		return "", false
	}
}

func firstOutboundServer(settings map[string]interface{}) string {
	for _, item := range decodeArray(settings["vnext"]) {
		if s := str(item["address"]); s != "" {
			return s
		}
	}
	for _, item := range decodeArray(settings["servers"]) {
		if s := firstNonEmpty(str(item["address"]), str(item["server"])); s != "" {
			return s
		}
	}
	return firstNonEmpty(str(settings["address"]), str(settings["server"]))
}

func firstOutboundPort(settings map[string]interface{}) interface{} {
	for _, item := range decodeArray(settings["vnext"]) {
		if p := portValue(item["port"]); p != nil {
			return p
		}
	}
	for _, item := range decodeArray(settings["servers"]) {
		if p := portValue(item["port"]); p != nil {
			return p
		}
	}
	return portValue(settings["port"])
}

func portValue(v interface{}) interface{} {
	switch x := v.(type) {
	case int:
		if x >= 1 && x <= 65535 {
			return x
		}
	case int64:
		if x >= 1 && x <= 65535 {
			return int(x)
		}
	case float64:
		if x >= 1 && x <= 65535 {
			return int(x)
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil && n >= 1 && n <= 65535 {
			return n
		}
	}
	return nil
}

func firstReceiverString(settings map[string]interface{}, keys ...string) string {
	if v := firstReceiverValue(settings, keys...); v != nil {
		return str(v)
	}
	return ""
}

func firstReceiverValue(settings map[string]interface{}, keys ...string) interface{} {
	for _, item := range decodeArray(settings["vnext"]) {
		for _, u := range decodeArray(item["users"]) {
			for _, key := range keys {
				if v, ok := u[key]; ok && v != nil {
					return v
				}
			}
		}
	}
	for _, item := range decodeArray(settings["servers"]) {
		for _, key := range keys {
			if v, ok := item[key]; ok && v != nil {
				return v
			}
		}
	}
	for _, key := range keys {
		if v, ok := settings[key]; ok && v != nil {
			return v
		}
	}
	return nil
}

func decodeStringArray(v interface{}) []string {
	if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
		return strings.Split(s, ",")
	}
	if arr, ok := v.([]string); ok {
		return arr
	}
	arr, ok := v.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s := strings.TrimSpace(str(item)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// convertXrayRule translates an Xray routing rule into Mihomo rules.
func convertXrayRule(rule map[string]interface{}, target string) ([]string, []string) {
	if target == "" {
		target = firstNonEmpty(str(rule["outboundTag"]), str(rule["balancerTag"]), "DIRECT")
	}
	var notes []string
	var domains, ips []string

	for _, domain := range append(decodeStringArray(rule["domain"]), decodeStringArray(rule["domains"])...) {
		domain = strings.TrimSpace(domain)
		switch {
		case domain == "":
			continue
		case strings.HasPrefix(domain, "geosite:"):
			domains = append(domains, "GEOSITE,"+strings.ToUpper(strings.TrimPrefix(domain, "geosite:")))
		case strings.HasPrefix(domain, "regexp:"):
			domains = append(domains, "DOMAIN-REGEX,"+strings.TrimPrefix(domain, "regexp:"))
		case strings.HasPrefix(domain, "keyword:"):
			domains = append(domains, "DOMAIN-KEYWORD,"+strings.TrimPrefix(domain, "keyword:"))
		case strings.HasPrefix(domain, "domain:"):
			domains = append(domains, "DOMAIN-SUFFIX,"+strings.TrimPrefix(domain, "domain:"))
		case strings.HasPrefix(domain, "full:"):
			domains = append(domains, "DOMAIN,"+strings.TrimPrefix(domain, "full:"))
		default:
			domains = append(domains, "DOMAIN-SUFFIX,"+domain)
			notes = append(notes, fmt.Sprintf("domain %q assumed to be a suffix match", domain))
		}
	}
	for _, ip := range append(decodeStringArray(rule["ip"]), decodeStringArray(rule["ips"])...) {
		ip = strings.TrimSpace(ip)
		switch {
		case ip == "":
			continue
		case strings.HasPrefix(ip, "geoip:"):
			ips = append(ips, "GEOIP,"+strings.ToUpper(strings.TrimPrefix(ip, "geoip:")))
		case strings.Contains(ip, "/"):
			ips = append(ips, "IP-CIDR,"+ip)
		default:
			ips = append(ips, "IP-CIDR,"+ip+"/32")
		}
	}

	var extras []string
	for _, p := range strings.Split(str(rule["port"]), ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			extras = append(extras, "(DST-PORT,"+p+")")
		}
	}
	for _, sp := range strings.Split(str(rule["sourcePort"]), ",") {
		sp = strings.TrimSpace(sp)
		if sp != "" {
			extras = append(extras, "(SRC-PORT,"+sp+")")
		}
	}
	for _, n := range strings.Split(str(rule["network"]), ",") {
		n = strings.ToLower(strings.TrimSpace(n))
		if n == "tcp" || n == "udp" {
			extras = append(extras, "(NETWORK,"+strings.ToUpper(n)+")")
		}
	}
	if len(decodeStringArray(rule["userEmail"])) > 0 {
		notes = append(notes, "userEmail condition has no Mihomo egress rule equivalent and was omitted")
	}
	if len(decodeStringArray(rule["inboundTag"])) > 0 {
		notes = append(notes, "inboundTag scope cannot be expressed on server egress rules and was omitted (rule applies to all traffic)")
	}
	if len(decodeStringArray(rule["sourceIP"])) > 0 {
		notes = append(notes, "sourceIP condition cannot be expressed on server egress rules and was omitted")
	}
	if len(decodeStringArray(rule["protocol"])) > 0 {
		notes = append(notes, "protocol condition cannot be expressed on server egress rules and was omitted")
	}

	primary := append(append([]string{}, domains...), ips...)
	if len(primary) == 0 {
		notes = append(notes, "rule has no domain or IP match and was not imported")
		return nil, notes
	}
	lines := make([]string, 0, len(primary))
	if len(domains) > 0 && len(ips) > 0 {
		for _, d := range domains {
			for _, ip := range ips {
				lines = append(lines, combineMihomoRule([]string{"(" + d + ")", "(" + ip + ")"}, extras, target))
			}
		}
	} else {
		for _, cond := range primary {
			lines = append(lines, combineMihomoRule([]string{"(" + cond + ")"}, extras, target))
		}
	}
	return lines, notes
}

func combineMihomoRule(conds, extras []string, target string) string {
	all := append(append([]string{}, conds...), extras...)
	if len(all) == 1 {
		inner := strings.TrimSuffix(strings.TrimPrefix(all[0], "("), ")")
		return inner + "," + target
	}
	return "AND,(" + strings.Join(all, ",") + ")," + target
}
