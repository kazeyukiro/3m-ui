package traffic

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/mihomo/api"
	mihomoConfig "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
	"gorm.io/gorm"
)

// Collector periodically polls Mihomo's external controller API
// (/connections) and turns the result into:
//   - a global traffic Snapshot (traffic.Service)
//   - TrafficRecord history + ProxyUser counters (traffic.UserService)
//   - an in-memory, API-exposable view of current connections
//
// Connection -> ProxyUser attribution follows the existing architecture
// exactly (Connection -> Listener -> ListenerUser -> ProxyUser) and never
// invents a new permission model. When a connection cannot be attributed
// without guessing, it is kept as unknown (ListenerID/ProxyUserID nil).
type Collector struct {
	db      *gorm.DB
	client  *api.Client
	svc     *Service
	userSvc *UserService

	mu               sync.Mutex
	prevConn         map[string]connSample
	lastConnections  []ConnectionView
	lastListenerName map[uint]string // listener ID -> name, cached for API consumers
	// baselineEstablished is set after the first successful /connections
	// snapshot. Connections present in that snapshot may have been opened
	// before the panel started (adopted live Mihomo process), so their
	// lifetime counters are not billable. Once the baseline exists, a
	// connection ID that was not sampled before must have started afterwards
	// and its current counters are credited on first sight.
	baselineEstablished bool
	// pending* accumulate billable deltas between FlushPending calls so
	// connection sampling can run faster than database writes/enforcement.
	pendingUser   map[uint]userDelta
	pendingNodes  map[nodeKey]nodeDeltaAccum
	pendingActive map[uint]struct{}
	// consecutiveMihomoFailures tracks failed collection cycles. After the
	// core has been unreachable for a while we clear online flags so the UI
	// does not show stale "online" users.
	consecutiveMihomoFailures int
	firstMihomoFailureAt      time.Time
	mihomoDownCleared         bool

	// lastUserRates holds each active user's real-time rate from the most
	// recent rate refresh; userRatesAt bounds how long it stays valid.
	lastUserRates map[uint]UserRate
	userRatesAt   time.Time
	// rateUser/rateActive accumulate samples until the next ~1s rate refresh
	// so fast connection sampling does not make the dashboard rates jumpy.
	rateUser     map[uint]userDelta
	rateActive   map[uint]struct{}
	lastRateAt   time.Time
	lastGlobalAt time.Time

	// Traffic activity drives the scheduler's sampling cadence: fast while
	// bytes are moving, slower while idle.
	prevUploadTotal   int64
	prevDownloadTotal int64
	totalsInitialized bool
	lastTrafficAt     time.Time
}

// UserRateStaleAfter is how long a last-collected per-user rate stays valid.
// Idle users fall back to 0 once the collector stops observing them.
const UserRateStaleAfter = 30 * time.Second

// mihomoOfflineAfter is how long the controller must stay unreachable before
// online markers are cleared. Kept independent of the sampling interval.
const mihomoOfflineAfter = 15 * time.Second

type connSample struct {
	upload   int64
	download int64
}

// userDelta is one tick's billable upload/download growth for a proxy user.
type userDelta struct {
	up, down int64
}

type nodeKey struct {
	uid, lid uint
}

type nodeDeltaAccum struct {
	up, down int64
	mult     float64
}

// NewCollector builds a Collector. baseURL/secret should point at Mihomo's
// external-controller (see mihomo/config.GetDefaultTemplate for the
// defaults 3m-ui writes into the generated Mihomo config).
func NewCollector(db *gorm.DB, baseURL, secret string, svc *Service, userSvc *UserService) *Collector {
	return &Collector{
		db:            db,
		client:        api.NewClient(baseURL, secret),
		svc:           svc,
		userSvc:       userSvc,
		prevConn:      make(map[string]connSample),
		pendingUser:   make(map[uint]userDelta),
		pendingNodes:  make(map[nodeKey]nodeDeltaAccum),
		pendingActive: make(map[uint]struct{}),
	}
}

// NewCollectorFromDefaults builds a Collector using the same
// external-controller address/secret the Config Engine writes into
// Mihomo's own config (mihomo/config.GetDefaultTemplate), so the collector
// talks to the same instance 3m-ui manages without introducing a second
// place to configure the controller address.
func NewCollectorFromDefaults(db *gorm.DB, svc *Service, userSvc *UserService) *Collector {
	tmpl := mihomoConfig.GetDefaultTemplate()
	return NewCollector(db, "http://"+tmpl.ExternalController, tmpl.Secret, svc, userSvc)
}

// CollectOnce performs a single sample and immediately flushes the pending
// per-user deltas to the database. The scheduler calls SampleOnce and
// FlushPending separately so connection sampling can run faster than the
// database/billing cycle.
func (c *Collector) CollectOnce() error {
	if err := c.SampleOnce(); err != nil {
		return err
	}
	return c.FlushPending()
}

// SampleOnce fetches one /connections snapshot, attributes connection byte
// growth to proxy users and accumulates it in memory. It does not write to
// the database; FlushPending persists accumulated deltas.
func (c *Collector) SampleOnce() error {
	tickStart := time.Now()
	connResp, connErr := c.client.Connections()
	if connErr != nil {
		clearOnline := false
		c.mu.Lock()
		c.consecutiveMihomoFailures++
		if c.firstMihomoFailureAt.IsZero() {
			c.firstMihomoFailureAt = tickStart
		}
		if !c.mihomoDownCleared && tickStart.Sub(c.firstMihomoFailureAt) >= mihomoOfflineAfter {
			clearOnline = true
		}
		c.lastUserRates = nil
		c.userRatesAt = time.Time{}
		c.mu.Unlock()
		// Once the core has been unreachable for a while, drop online markers
		// so the dashboard does not keep showing users as online.
		if clearOnline && c.userSvc != nil {
			if err := c.userSvc.MarkOfflineImmediate(nil); err != nil {
				log.Printf("traffic: clear online after mihomo failures: %v", err)
			} else {
				c.mu.Lock()
				c.mihomoDownCleared = true
				c.mu.Unlock()
			}
		}
		return fmt.Errorf("fetch mihomo connections: %w", connErr)
	}
	c.mu.Lock()
	c.consecutiveMihomoFailures = 0
	c.firstMihomoFailureAt = time.Time{}
	c.mihomoDownCleared = false
	prevConn := c.prevConn
	baselineEstablished := c.baselineEstablished
	c.mu.Unlock()

	listenerNameToID, listenerIDToName, listenerMultMap, err := c.loadListeners()
	if err != nil {
		return fmt.Errorf("load listeners: %w", err)
	}
	listenerUsers, err := c.loadListenerUsers()
	if err != nil {
		return fmt.Errorf("load listener users: %w", err)
	}
	userListeners := invertListenerUsers(listenerUsers)
	idToName, inboundKeyToID, err := c.loadUserIdentities()
	if err != nil {
		return fmt.Errorf("load proxy user identities: %w", err)
	}

	nextPrev := make(map[string]connSample, len(connResp.Connections))
	views := make([]ConnectionView, 0, len(connResp.Connections))

	userDeltas := make(map[uint]userDelta)
	tickNodes := make(map[nodeKey]nodeDeltaAccum)
	tickActive := make(map[uint]struct{})
	listenerMult := listenerMultMap
	if listenerMult == nil {
		listenerMult = make(map[uint]float64)
	}
	activeUserIDs := make([]uint, 0)
	seenUser := make(map[uint]bool)

	for _, conn := range connResp.Connections {
		prev, known := prevConn[conn.ID]
		var deltaUp, deltaDown int64
		switch {
		case known:
			deltaUp = conn.Upload - prev.upload
			deltaDown = conn.Download - prev.download
			if deltaUp < 0 {
				deltaUp = conn.Upload // counter reset mid-connection
			}
			if deltaDown < 0 {
				deltaDown = conn.Download
			}
		case baselineEstablished:
			// A connection ID not present in the previous snapshot started
			// after observation began, so its counters began at zero. Credit
			// the full current value; this is what captures short-lived
			// connections that are seen only once before they close.
			deltaUp = conn.Upload
			deltaDown = conn.Download
		default:
			// First successful snapshot: these connections may predate the
			// panel (adopted live Mihomo process). Their Upload/Download are
			// lifetime totals that were already billed before the restart —
			// charging them again spiked users over quota. Subsequent ticks
			// bill only growth (or new connections).
		}
		nextPrev[conn.ID] = connSample{upload: conn.Upload, download: conn.Download}

		view := ConnectionView{
			ID:       conn.ID,
			Upload:   conn.Upload,
			Download: conn.Download,
		}

		var listenerID *uint
		var listenerName string
		var network, host, sourceIP, destIP, destPort, inboundUser, inboundName string
		if conn.Metadata != nil {
			network = conn.Metadata.Network
			host = conn.Metadata.Host
			sourceIP = conn.Metadata.SourceIP
			destIP = conn.Metadata.DestinationIP
			destPort = conn.Metadata.DestinationPort
			inboundUser = conn.Metadata.InboundUser
			inboundName = conn.Metadata.InboundName
			if id, ok := resolveListenerID(listenerNameToID, inboundName, destPort); ok {
				lid := id
				listenerID = &lid
				if n, ok := listenerIDToName[lid]; ok {
					listenerName = n
				} else {
					listenerName = inboundName
				}
			}
		}
		if network == "" {
			network = conn.Network // fall back to deprecated top-level field
		}
		view.Network = network
		view.Host = host
		view.SourceIP = sourceIP
		view.DestinationIP = destIP
		view.DestinationPort = destPort
		view.ListenerID = listenerID
		view.ListenerName = listenerName
		view.Rule = conn.Rule
		view.Chains = conn.Chains
		view.Start = conn.Start

		// Attribution (order of confidence):
		//  1) inboundUser → ProxyUser (UUID / username)
		//  2) single-user listener fallback
		//  3) if user known but node missing: sole bound listener for that user
		//  4) if node known but user missing already handled in (2)
		var proxyUserID *uint
		if uid, ok := resolveProxyUser(inboundKeyToID, inboundUser); ok {
			proxyUserID = &uid
		} else if listenerID != nil {
			if uid, ok := soleUserForListener(listenerUsers, *listenerID); ok {
				proxyUserID = &uid
			}
		}
		// Fill missing node from user's sole binding (VLESS name mismatch recovery).
		if proxyUserID != nil && listenerID == nil {
			if lid, ok := soleListenerForUser(userListeners, *proxyUserID); ok {
				listenerID = &lid
				if n, ok := listenerIDToName[lid]; ok {
					listenerName = n
					view.ListenerName = n
				}
				view.ListenerID = listenerID
			}
		}
		// If both known, prefer counting on that node even when inboundName was fuzzy.

		if proxyUserID != nil {
			view.ProxyUserID = proxyUserID
			view.Username = idToName[*proxyUserID]
			mult := 1.0
			if listenerID != nil {
				if m, ok := listenerMult[*listenerID]; ok {
					mult = m
				}
				nk := nodeKey{uid: *proxyUserID, lid: *listenerID}
				nd := tickNodes[nk]
				nd.up += deltaUp
				nd.down += deltaDown
				nd.mult = mult
				tickNodes[nk] = nd
			}
			d := userDeltas[*proxyUserID]
			d.up += billable(deltaUp, mult)
			d.down += billable(deltaDown, mult)
			userDeltas[*proxyUserID] = d
			tickActive[*proxyUserID] = struct{}{}
			if !seenUser[*proxyUserID] {
				seenUser[*proxyUserID] = true
				activeUserIDs = append(activeUserIDs, *proxyUserID)
			}
		}

		views = append(views, view)
	}

	// Global dashboard counters come from Mihomo's cumulative totals. Refresh
	// at most once per second so the rate shown in the UI is a ~1s sample
	// rather than a noisy 100ms slice, and skipping the /traffic request
	// avoids its one-second blocking wait on every tick.
	c.mu.Lock()
	globalDue := c.lastGlobalAt.IsZero() || tickStart.Sub(c.lastGlobalAt) >= time.Second
	if globalDue {
		c.lastGlobalAt = tickStart
	}
	c.mu.Unlock()
	if globalDue && c.svc != nil {
		c.svc.Update(connResp.UploadTotal, connResp.DownloadTotal, len(connResp.Connections))
	}

	c.mu.Lock()
	c.prevConn = nextPrev
	c.lastConnections = views
	c.lastListenerName = listenerIDToName
	c.baselineEstablished = true
	if c.pendingUser == nil {
		c.pendingUser = make(map[uint]userDelta)
	}
	if c.pendingNodes == nil {
		c.pendingNodes = make(map[nodeKey]nodeDeltaAccum)
	}
	if c.pendingActive == nil {
		c.pendingActive = make(map[uint]struct{})
	}
	if c.rateUser == nil {
		c.rateUser = make(map[uint]userDelta)
	}
	if c.rateActive == nil {
		c.rateActive = make(map[uint]struct{})
	}
	for uid, d := range userDeltas {
		cur := c.pendingUser[uid]
		cur.up += d.up
		cur.down += d.down
		c.pendingUser[uid] = cur

		rc := c.rateUser[uid]
		rc.up += d.up
		rc.down += d.down
		c.rateUser[uid] = rc
	}
	for _, uid := range activeUserIDs {
		c.rateActive[uid] = struct{}{}
	}
	for nk, nd := range tickNodes {
		cur := c.pendingNodes[nk]
		cur.up += nd.up
		cur.down += nd.down
		cur.mult = nd.mult
		c.pendingNodes[nk] = cur
	}
	for uid := range tickActive {
		c.pendingActive[uid] = struct{}{}
	}
	if c.totalsInitialized && (connResp.UploadTotal > c.prevUploadTotal || connResp.DownloadTotal > c.prevDownloadTotal) {
		c.lastTrafficAt = tickStart
	}
	c.prevUploadTotal = connResp.UploadTotal
	c.prevDownloadTotal = connResp.DownloadTotal
	c.totalsInitialized = true
	if c.lastRateAt.IsZero() || tickStart.Sub(c.lastRateAt) >= time.Second {
		elapsedRate := tickStart.Sub(c.lastRateAt)
		if c.lastRateAt.IsZero() || elapsedRate <= 0 {
			elapsedRate = time.Second
		}
		rateActiveIDs := make([]uint, 0, len(c.rateActive))
		for uid := range c.rateActive {
			rateActiveIDs = append(rateActiveIDs, uid)
		}
		c.lastUserRates = computeUserRates(rateActiveIDs, c.rateUser, elapsedRate)
		c.userRatesAt = time.Now()
		c.rateUser = make(map[uint]userDelta)
		c.rateActive = make(map[uint]struct{})
		c.lastRateAt = tickStart
	}
	c.mu.Unlock()

	return nil
}

// FlushPending persists accumulated per-user and per-node deltas, updates
// online markers and clears the pending buffers. Deltas whose database write
// fails are kept for the next flush instead of being dropped.
func (c *Collector) FlushPending() error {
	if c == nil || c.userSvc == nil {
		return nil
	}
	c.mu.Lock()
	pendingUser := c.pendingUser
	pendingNodes := c.pendingNodes
	pendingActive := c.pendingActive
	c.pendingUser = make(map[uint]userDelta)
	c.pendingNodes = make(map[nodeKey]nodeDeltaAccum)
	c.pendingActive = make(map[uint]struct{})
	c.mu.Unlock()

	nodesByUser := make(map[uint][]NodeDelta)
	for nk, nd := range pendingNodes {
		if nd.up == 0 && nd.down == 0 {
			continue
		}
		mult := 1.0
		if nd.mult > 0 {
			mult = nd.mult
		}
		nodesByUser[nk.uid] = append(nodesByUser[nk.uid], NodeDelta{
			ListenerID: nk.lid, Up: nd.up, Down: nd.down, Multiplier: mult,
		})
	}

	for uid, d := range pendingUser {
		parts := nodesByUser[uid]
		delete(nodesByUser, uid)
		if d.up == 0 && d.down == 0 && len(parts) == 0 {
			continue
		}
		if err := c.userSvc.AddSampleDetailed(uid, d.up, d.down, parts, true); err != nil {
			log.Printf("traffic: record sample for user %d failed: %v", uid, err)
			c.requeueUser(uid, d, parts)
		}
	}
	// Defensive: node parts normally share a user entry above, but flush any
	// leftover keys so no raw byte growth is silently dropped.
	for uid, parts := range nodesByUser {
		if err := c.userSvc.AddSampleDetailed(uid, 0, 0, parts, true); err != nil {
			log.Printf("traffic: record node sample for user %d failed: %v", uid, err)
			c.requeueUser(uid, userDelta{}, parts)
		}
	}

	activeUserIDs := make([]uint, 0, len(pendingActive))
	for uid := range pendingActive {
		activeUserIDs = append(activeUserIDs, uid)
	}
	// Mark every user with an attributed connection online, including idle
	// connections with zero byte delta (keep-alive / no traffic yet).
	if err := c.userSvc.MarkOnline(activeUserIDs); err != nil {
		log.Printf("traffic: mark online failed: %v", err)
	}
	if c.db != nil {
		for _, uid := range activeUserIDs {
			user.TouchFirstUse(c.db, uid)
		}
	}
	if err := c.userSvc.MarkOffline(activeUserIDs); err != nil {
		return fmt.Errorf("update online status: %w", err)
	}
	return nil
}

func (c *Collector) requeueUser(uid uint, d userDelta, parts []NodeDelta) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pendingUser == nil {
		c.pendingUser = make(map[uint]userDelta)
	}
	if c.pendingNodes == nil {
		c.pendingNodes = make(map[nodeKey]nodeDeltaAccum)
	}
	cur := c.pendingUser[uid]
	cur.up += d.up
	cur.down += d.down
	c.pendingUser[uid] = cur
	for _, p := range parts {
		if p.ListenerID == 0 {
			continue
		}
		nk := nodeKey{uid: uid, lid: p.ListenerID}
		nd := c.pendingNodes[nk]
		nd.up += p.Up
		nd.down += p.Down
		nd.mult = p.Multiplier
		c.pendingNodes[nk] = nd
	}
}

// NextSampleInterval chooses the delay before the next /connections poll.
// While bytes are moving it samples fast enough that the tail a closed
// connection moves between polls is negligible; when traffic is idle it backs
// off so an idle panel does not hammer the controller. Very large connection
// tables slow down to keep snapshot encoding bounded.
func (c *Collector) NextSampleInterval() time.Duration {
	if c == nil {
		return idleSampleInterval
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lastTrafficAt.IsZero() || time.Since(c.lastTrafficAt) > 2*time.Second {
		return idleSampleInterval
	}
	switch n := len(c.lastConnections); {
	case n <= 200:
		return activeSampleInterval
	case n <= 1000:
		return 100 * time.Millisecond
	default:
		return 250 * time.Millisecond
	}
}

// computeUserRates converts this tick's billable per-user deltas into
// bytes/second using the real elapsed time since the previous successful tick.
func computeUserRates(activeUserIDs []uint, deltas map[uint]userDelta, elapsed time.Duration) map[uint]UserRate {
	secs := elapsed.Seconds()
	if secs <= 0 {
		secs = 1
	}
	rates := make(map[uint]UserRate, len(activeUserIDs))
	add := func(uid uint, d userDelta) {
		rates[uid] = UserRate{
			UploadRate:   int64(float64(d.up) / secs),
			DownloadRate: int64(float64(d.down) / secs),
		}
	}
	for _, uid := range activeUserIDs {
		add(uid, deltas[uid])
	}
	for uid, d := range deltas {
		if _, ok := rates[uid]; !ok {
			add(uid, d)
		}
	}
	return rates
}

// UserRates returns a copy of the latest per-user real-time rates. It returns
// nil when no recent successful collection exists (callers treat that as 0).
func (c *Collector) UserRates() map[uint]UserRate {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.lastUserRates) == 0 || c.userRatesAt.IsZero() || time.Since(c.userRatesAt) > UserRateStaleAfter {
		return nil
	}
	out := make(map[uint]UserRate, len(c.lastUserRates))
	for id, r := range c.lastUserRates {
		out[id] = r
	}
	return out
}

// CurrentConnections returns the most recently mapped connection snapshot.
func (c *Collector) CurrentConnections() []ConnectionView {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]ConnectionView, len(c.lastConnections))
	copy(out, c.lastConnections)
	return out
}

func (c *Collector) loadListeners() (nameToID map[string]uint, idToName map[uint]string, mult map[uint]float64, err error) {
	var rows []struct {
		ID                uint
		Name              string
		TrafficMultiplier float64
	}
	if err := c.db.Model(&models.Listener{}).Select("id", "name", "traffic_multiplier").Find(&rows).Error; err != nil {
		return nil, nil, nil, err
	}
	nameToID = make(map[string]uint, len(rows)*3)
	idToName = make(map[uint]string, len(rows))
	mult = make(map[uint]float64, len(rows))
	for _, r := range rows {
		idToName[r.ID] = r.Name
		mult[r.ID] = clampMultiplier(r.TrafficMultiplier)
		for _, key := range listenerNameKeys(r.Name) {
			nameToID[key] = r.ID
		}
	}
	return nameToID, idToName, mult, nil
}

// listenerNameKeys returns lookup keys for a panel listener name.
func listenerNameKeys(name string) []string {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	lower := strings.ToLower(name)
	out := []string{name, lower}
	if lower != name {
		out = append(out, lower)
	}
	return uniqueStrings(out)
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// resolveListenerID maps Mihomo inboundName to a Listener ID (exact + case-insensitive).
func resolveListenerID(nameToID map[string]uint, inboundName, _ string) (uint, bool) {
	inboundName = strings.TrimSpace(inboundName)
	if inboundName == "" {
		return 0, false
	}
	if id, ok := nameToID[inboundName]; ok {
		return id, true
	}
	if id, ok := nameToID[strings.ToLower(inboundName)]; ok {
		return id, true
	}
	return 0, false
}

// resolveProxyUser maps inboundUser to ProxyUser ID.
func resolveProxyUser(inboundKeyToID map[string]uint, inboundUser string) (uint, bool) {
	key := strings.TrimSpace(inboundUser)
	if key == "" {
		return 0, false
	}
	if id, ok := inboundKeyToID[key]; ok {
		return id, true
	}
	lower := strings.ToLower(key)
	if id, ok := inboundKeyToID[lower]; ok {
		return id, true
	}
	compact := strings.ReplaceAll(lower, "-", "")
	if id, ok := inboundKeyToID[compact]; ok {
		return id, true
	}
	return 0, false
}

// soleUserForListener returns the only bound user when the listener has exactly one.
func soleUserForListener(listenerUsers map[uint][]uint, lid uint) (uint, bool) {
	ids := listenerUsers[lid]
	if len(ids) == 1 {
		return ids[0], true
	}
	return 0, false
}

// soleListenerForUser returns the only bound listener when the user has exactly one.
func soleListenerForUser(userListeners map[uint][]uint, uid uint) (uint, bool) {
	ids := userListeners[uid]
	if len(ids) == 1 {
		return ids[0], true
	}
	return 0, false
}

func invertListenerUsers(listenerUsers map[uint][]uint) map[uint][]uint {
	out := make(map[uint][]uint)
	for lid, uids := range listenerUsers {
		for _, uid := range uids {
			out[uid] = append(out[uid], lid)
		}
	}
	return out
}

// loadListenerUsers returns, for each Listener ID, the ProxyUser IDs bound
// to it via ListenerUser -- the existing join table. No new relationship is
// introduced.
func (c *Collector) loadListenerUsers() (map[uint][]uint, error) {
	var rows []struct {
		ListenerID  uint
		ProxyUserID uint
	}
	if err := c.db.Model(&models.ListenerUser{}).Select("listener_id, proxy_user_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[uint][]uint)
	for _, r := range rows {
		out[r.ListenerID] = append(out[r.ListenerID], r.ProxyUserID)
	}
	return out, nil
}

// loadUserIdentities returns id→username for display and a reverse map from
// Mihomo inboundUser strings (panel username or UUID) → ProxyUser ID.
func (c *Collector) loadUserIdentities() (idToName map[uint]string, inboundKeyToID map[string]uint, err error) {
	var rows []struct {
		ID       uint
		Username string
		UUID     string
	}
	if err := c.db.Model(&models.ProxyUser{}).Select("id, username, uuid").Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	idToName = make(map[uint]string, len(rows))
	inboundKeyToID = make(map[string]uint, len(rows)*3)
	for _, r := range rows {
		idToName[r.ID] = r.Username
		if u := strings.TrimSpace(r.Username); u != "" {
			inboundKeyToID[u] = r.ID
			inboundKeyToID[strings.ToLower(u)] = r.ID
		}
		if id := strings.TrimSpace(r.UUID); id != "" {
			inboundKeyToID[id] = r.ID
			inboundKeyToID[strings.ToLower(id)] = r.ID
			compact := strings.ReplaceAll(strings.ToLower(id), "-", "")
			if compact != "" && compact != strings.ToLower(id) {
				inboundKeyToID[compact] = r.ID
			}
		}
	}
	return idToName, inboundKeyToID, nil
}
