// Package vpngate integrates VPNGate volunteer OpenVPN servers as lightweight
// native Mihomo `openvpn` outbounds. It runs no VPN daemon, creates no TUN
// interfaces and installs no policy routes: all connection handling is done
// in-process by the bundled Mihomo core's OpenVPN transport.
package vpngate

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/netutil"
)

const (
	DefaultCSVURL      = "https://www.vpngate.net/api/iphone/"
	defaultISPBatchURL = "http://ip-api.com/batch?fields=status,query,isp,org,as"
	maxCSVBytes        = 16 << 20
	csvCacheTTL        = 10 * time.Minute
	ispCacheTTL        = 24 * time.Hour
	ispCacheMaxEntries = 4096
	csvStaleMaxAge     = 24 * time.Hour
)

type rawServer struct {
	summary ServerSummary
	ovpnB64 string
	message string
}

// ServerSummary is the public JSON view of one VPNGate node (without the bulky
// base64 OpenVPN configuration or private keys).
type ServerSummary struct {
	HostName     string `json:"host_name"`
	IP           string `json:"ip"`
	CountryLong  string `json:"country_long"`
	CountryShort string `json:"country_short"`
	Score        int64  `json:"score"`
	Ping         int    `json:"ping"`
	Speed        int64  `json:"speed"`
	Sessions     int64  `json:"sessions"`
	LogType      string `json:"log_type"`
	Operator     string `json:"operator"`
	ISP          string `json:"isp,omitempty"`
	Org          string `json:"org,omitempty"`
	AS           string `json:"as,omitempty"`
	HasOvpn      bool   `json:"has_ovpn"`
}

type ispRecord struct {
	isp, org, as string
	at           time.Time
}

// Service holds in-memory caches only; no background goroutines or daemons.
type Service struct {
	mu               sync.Mutex
	servers          []rawServer
	fetchedAt        time.Time
	ispCache         map[string]ispRecord
	lastISPLookupErr string

	csvClient   *http.Client
	ispClient   *http.Client
	csvURL      string
	ispBatchURL string
}

// NewService creates a production service with SSRF-guarded CSV downloading.
func NewService() *Service {
	return NewServiceWithClients(
		netutil.NewSafeHTTPClient(25*time.Second),
		&http.Client{Timeout: 12 * time.Second},
		DefaultCSVURL,
		defaultISPBatchURL,
	)
}

// NewServiceWithClients builds a service with custom endpoints/clients (used by
// unit tests against local httptest servers).
func NewServiceWithClients(csvClient, ispClient *http.Client, csvURL, ispBatchURL string) *Service {
	if csvClient == nil {
		csvClient = &http.Client{Timeout: 25 * time.Second}
	}
	if ispClient == nil {
		ispClient = &http.Client{Timeout: 12 * time.Second}
	}
	if csvURL == "" {
		csvURL = DefaultCSVURL
	}
	if ispBatchURL == "" {
		ispBatchURL = defaultISPBatchURL
	}
	return &Service{
		ispCache:    make(map[string]ispRecord),
		csvClient:   csvClient,
		ispClient:   ispClient,
		csvURL:      csvURL,
		ispBatchURL: ispBatchURL,
	}
}

// ListQuery filters VPNGate servers.
type ListQuery struct {
	Country string
	ISP     string
	Keyword string
	Refresh bool
	Limit   int
}

type CountryCount struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type ListResult struct {
	Servers       []ServerSummary `json:"servers"`
	Countries     []CountryCount  `json:"countries"`
	TotalMatching int             `json:"total_matching"`
	FetchedAt     time.Time       `json:"fetched_at"`
	Cached        bool            `json:"cached"`
	ISPLookupErr  string          `json:"isp_lookup_error,omitempty"`
}

// List returns cached/fresh VPNGate nodes filtered by country, ISP and keyword.
func (s *Service) List(ctx context.Context, q ListQuery) (ListResult, error) {
	s.mu.Lock()
	fresh := len(s.servers) > 0 && time.Since(s.fetchedAt) < csvCacheTTL
	if !q.Refresh && fresh {
		snapshot := append([]rawServer(nil), s.servers...)
		fetchedAt := s.fetchedAt
		s.mu.Unlock()
		return s.filterAndBuild(snapshot, fetchedAt, true, q, ctx), nil
	}
	s.mu.Unlock()

	freshList, fetchedAt, err := s.fetchCSV(ctx)
	if err != nil {
		// Serve stale cache on fetch failure if we have one (explicitly marked).
		s.mu.Lock()
		cachedLen := len(s.servers)
		snapshot := append([]rawServer(nil), s.servers...)
		staleAt := s.fetchedAt
		s.mu.Unlock()
		if cachedLen > 0 && time.Since(staleAt) <= csvStaleMaxAge {
			res := s.filterAndBuild(snapshot, staleAt, true, q, ctx)
			if res.ISPLookupErr == "" {
				res.ISPLookupErr = "refresh failed, serving cached list: " + err.Error()
			}
			return res, nil
		}
		if cachedLen > 0 {
			// Drop an expired stale list instead of pinning the last fetch in
			// memory forever when upstream stays unreachable.
			s.mu.Lock()
			s.servers = nil
			s.fetchedAt = time.Time{}
			s.mu.Unlock()
		}
		return ListResult{}, err
	}
	return s.filterAndBuild(freshList, fetchedAt, false, q, ctx), nil
}

func (s *Service) fetchCSV(ctx context.Context) ([]rawServer, time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.csvURL, nil)
	if err != nil {
		return nil, time.Time{}, err
	}
	req.Header.Set("User-Agent", "3m-ui-vpngate/1.0")
	resp, err := s.csvClient.Do(req)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("fetch VPNGate list: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, time.Time{}, fmt.Errorf("fetch VPNGate list: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCSVBytes+1))
	if err != nil {
		return nil, time.Time{}, err
	}
	if len(body) > maxCSVBytes {
		return nil, time.Time{}, errors.New("VPNGate list exceeds 16 MiB limit")
	}
	parsed, err := parseCSV(body)
	if err != nil {
		return nil, time.Time{}, err
	}
	sort.SliceStable(parsed, func(i, j int) bool { return parsed[i].summary.Score > parsed[j].summary.Score })

	now := time.Now().UTC()
	s.mu.Lock()
	s.servers = parsed
	s.fetchedAt = now
	s.mu.Unlock()
	return parsed, now, nil
}

func parseCSV(data []byte) ([]rawServer, error) {
	br := bufio.NewReader(bytes.NewReader(data))
	// Line 1 is "*vpn_servers"; line 2 is "#HostName,IP,...".
	if _, err := br.ReadString('\n'); err != nil {
		return nil, errors.New("VPNGate response is empty")
	}
	headerLine, err := br.ReadString('\n')
	if err != nil {
		return nil, errors.New("VPNGate response has no header row")
	}
	headerLine = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(headerLine), "#"))
	hr := csv.NewReader(strings.NewReader(headerLine))
	cols, err := hr.Read()
	if err != nil {
		return nil, fmt.Errorf("parse VPNGate header: %w", err)
	}
	idx := map[string]int{}
	for i, c := range cols {
		idx[strings.TrimSpace(c)] = i
	}
	for _, col := range []string{"HostName", "IP", "CountryShort", "OpenVPN_ConfigData_Base64"} {
		if _, ok := idx[col]; !ok {
			return nil, fmt.Errorf("VPNGate CSV missing column %s", col)
		}
	}

	r := csv.NewReader(br)
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	out := make([]rawServer, 0, 128)
	seenIP := make(map[string]bool)
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			continue // skip malformed row without aborting the whole list
		}
		if len(rec) == 0 || strings.HasPrefix(strings.TrimSpace(rec[0]), "#") {
			continue
		}
		get := func(col string) string {
			i, ok := idx[col]
			if !ok || i >= len(rec) {
				return ""
			}
			return strings.TrimSpace(rec[i])
		}
		ip := get("IP")
		if ip == "" || seenIP[ip] {
			continue
		}
		ovpn := get("OpenVPN_ConfigData_Base64")
		if ovpn == "" {
			continue
		}
		seenIP[ip] = true
		out = append(out, rawServer{
			ovpnB64: ovpn,
			message: get("Message"),
			summary: ServerSummary{
				HostName:     get("HostName"),
				IP:           ip,
				CountryLong:  get("CountryLong"),
				CountryShort: strings.ToUpper(get("CountryShort")),
				Score:        int64(atoiDefault(get("Score"), 0)),
				Ping:         atoiDefault(get("Ping"), 0),
				Speed:        int64(atoiDefault(get("Speed"), 0)),
				Sessions:     int64(atoiDefault(get("NumVpnSessions"), 0)),
				LogType:      get("LogType"),
				Operator:     get("Operator"),
				HasOvpn:      true,
			},
		})
	}
	if len(out) == 0 {
		return nil, errors.New("VPNGate response contained no usable servers")
	}
	return out, nil
}

func atoiDefault(s string, fallback int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return n
}

func (s *Service) filterAndBuild(all []rawServer, fetchedAt time.Time, cached bool, q ListQuery, ctx context.Context) ListResult {
	countryMap := map[string]CountryCount{}
	var countryFiltered []rawServer
	cc := strings.ToUpper(strings.TrimSpace(q.Country))
	for _, r := range all {
		c := r.summary.CountryShort
		if c != "" {
			key := c
			entry := countryMap[key]
			if entry.Code == "" {
				entry.Code = c
				entry.Name = firstNonEmptyStr(r.summary.CountryLong, c)
			}
			entry.Count++
			countryMap[key] = entry
		}
		if cc != "" {
			if !strings.EqualFold(r.summary.CountryShort, cc) && !strings.Contains(strings.ToLower(r.summary.CountryLong), strings.ToLower(strings.TrimSpace(q.Country))) {
				continue
			}
		}
		countryFiltered = append(countryFiltered, r)
	}
	countries := make([]CountryCount, 0, len(countryMap))
	for _, c := range countryMap {
		countries = append(countries, c)
	}
	sort.Slice(countries, func(i, j int) bool { return countries[i].Count > countries[j].Count })

	ispErr := ""
	ispQuery := strings.ToLower(strings.TrimSpace(q.ISP))
	if ispQuery != "" {
		ips := make([]string, 0, len(countryFiltered))
		for _, r := range countryFiltered {
			ips = append(ips, r.summary.IP)
		}
		ispErr = s.enrichISP(ctx, ips)
	}
	keyword := strings.ToLower(strings.TrimSpace(q.Keyword))
	out := make([]ServerSummary, 0, len(countryFiltered))
	s.mu.Lock()
	for _, r := range countryFiltered {
		sum := r.summary
		if info, ok := s.ispCache[sum.IP]; ok {
			sum.ISP, sum.Org, sum.AS = info.isp, info.org, info.as
		}
		if ispQuery != "" {
			hay := strings.ToLower(sum.ISP + " " + sum.Org + " " + sum.AS)
			if !strings.Contains(hay, ispQuery) {
				continue
			}
		}
		if keyword != "" {
			hay := strings.ToLower(sum.IP + " " + sum.HostName + " " + sum.Operator + " " + r.message + " " + sum.ISP + " " + sum.CountryLong)
			if !strings.Contains(hay, keyword) {
				continue
			}
		}
		out = append(out, sum)
	}
	if ispErr == "" {
		ispErr = s.lastISPLookupErr
	}
	s.mu.Unlock()

	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	total := len(out)
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return ListResult{
		Servers: out, Countries: countries, TotalMatching: total,
		FetchedAt: fetchedAt, Cached: cached, ISPLookupErr: ispErr,
	}
}

type ipAPIItem struct {
	Status string `json:"status"`
	Query  string `json:"query"`
	ISP    string `json:"isp"`
	Org    string `json:"org"`
	AS     string `json:"as"`
}

// enrichISP performs batched IP->ISP lookups (<=100 IPs per HTTP request) and
// caches results in memory for 24h. At most 3 batches (300 IPs) per call.
func (s *Service) enrichISP(ctx context.Context, ips []string) string {
	needSet := map[string]bool{}
	s.mu.Lock()
	for _, ip := range ips {
		if ip == "" {
			continue
		}
		if info, ok := s.ispCache[ip]; ok && time.Since(info.at) < ispCacheTTL {
			continue
		}
		needSet[ip] = true
	}
	s.mu.Unlock()
	if len(needSet) == 0 {
		return ""
	}
	need := make([]string, 0, len(needSet))
	for ip := range needSet {
		need = append(need, ip)
	}
	sort.Strings(need)

	lastErr := ""
	batches := 0
	for start := 0; start < len(need) && batches < 3; start += 100 {
		end := start + 100
		if end > len(need) {
			end = len(need)
		}
		batches++
		payload, _ := json.Marshal(need[start:end])
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.ispBatchURL, bytes.NewReader(payload))
		if err != nil {
			lastErr = err.Error()
			break
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := s.ispClient.Do(req)
		if err != nil {
			lastErr = err.Error()
			break
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Sprintf("ISP batch lookup HTTP %d", resp.StatusCode)
			continue
		}
		var items []ipAPIItem
		if err := json.Unmarshal(body, &items); err != nil {
			lastErr = "ISP batch lookup returned invalid JSON"
			continue
		}
		now := time.Now()
		s.mu.Lock()
		s.pruneISPCacheLocked(now)
		for _, it := range items {
			if it.Status == "success" && it.Query != "" {
				s.ispCache[it.Query] = ispRecord{isp: it.ISP, org: it.Org, as: it.AS, at: now}
			}
		}
		s.enforceISPCacheCapLocked()
		s.mu.Unlock()
	}
	s.mu.Lock()
	s.lastISPLookupErr = lastErr
	s.mu.Unlock()
	return lastErr
}

// pruneISPCacheLocked drops expired entries; callers must hold s.mu.
func (s *Service) pruneISPCacheLocked(now time.Time) {
	for ip, rec := range s.ispCache {
		if now.Sub(rec.at) >= ispCacheTTL {
			delete(s.ispCache, ip)
		}
	}
}

// enforceISPCacheCapLocked bounds the ISP cache so repeated lookups for new IPs
// cannot grow memory without limit. Oldest entries are evicted first.
func (s *Service) enforceISPCacheCapLocked() {
	if len(s.ispCache) <= ispCacheMaxEntries {
		return
	}
	type kv struct {
		ip string
		at time.Time
	}
	entries := make([]kv, 0, len(s.ispCache))
	for ip, rec := range s.ispCache {
		entries = append(entries, kv{ip, rec.at})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].at.Before(entries[j].at) })
	for i := 0; i < len(entries)-ispCacheMaxEntries; i++ {
		delete(s.ispCache, entries[i].ip)
	}
}

// Entry is an internal selection pairing summary with its OpenVPN config.
type Entry struct {
	Summary ServerSummary
	OvpnB64 string
}

// LookupByIPs returns cached servers for the given IPs, refreshing CSV cache
// first if empty or expired.
func (s *Service) LookupByIPs(ctx context.Context, ips []string) ([]Entry, error) {
	s.mu.Lock()
	if len(s.servers) == 0 || time.Since(s.fetchedAt) >= csvCacheTTL {
		s.mu.Unlock()
		if _, _, err := s.fetchCSV(ctx); err != nil {
			return nil, err
		}
		s.mu.Lock()
	}
	defer s.mu.Unlock()
	wantMap := make(map[string]bool, len(ips))
	for _, ip := range ips {
		wantMap[strings.TrimSpace(ip)] = true
	}
	var out []Entry
	for _, r := range s.servers {
		if wantMap[r.summary.IP] {
			out = append(out, Entry{Summary: r.summary, OvpnB64: r.ovpnB64})
		}
	}
	return out, nil
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// FilterEntries returns selected raw entries matching the filter (top `limit` by score).
func (s *Service) FilterEntries(ctx context.Context, q ListQuery) []Entry {
	if q.Limit <= 0 {
		q.Limit = 3
	}
	if q.Limit > 10 {
		q.Limit = 10
	}
	s.mu.Lock()
	if len(s.servers) == 0 || q.Refresh || time.Since(s.fetchedAt) >= csvCacheTTL {
		s.mu.Unlock()
		_, _, _ = s.fetchCSV(ctx)
		s.mu.Lock()
	}
	all := append([]rawServer(nil), s.servers...)
	s.mu.Unlock()
	res := s.filterAndBuild(all, time.Now(), true, ListQuery{Country: q.Country, ISP: q.ISP, Keyword: q.Keyword, Limit: q.Limit}, ctx)
	byIP := make(map[string]string, len(res.Servers))
	for _, sum := range res.Servers {
		byIP[sum.IP] = ""
	}
	var out []Entry
	for _, r := range all {
		if _, ok := byIP[r.summary.IP]; ok {
			out = append(out, Entry{Summary: r.summary, OvpnB64: r.ovpnB64})
		}
	}
	return out
}
