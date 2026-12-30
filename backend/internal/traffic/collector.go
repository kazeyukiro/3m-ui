package traffic

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kazeyukiro/3m-ui/backend/internal/database"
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

	// secretProvider resolves the controller secret on every sample so a
	// config apply/secret rotation does not leave the collector stuck on 401.
	secretProvider func() string
	// attrMu guards the attribution snapshot cache. The underlying tables are
	// reloaded only when database.AttributionGeneration advances (CRUD writes)
	// instead of on every 250ms sample.
	attrMu      sync.Mutex
	attribution *attributionSnapshot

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

// attributionSnapshot is the cached result of the three attribution queries.
type attributionSnapshot struct {
	generation       uint64
	idToName         map[uint]string
	identities       userIdentityIndex
	listenerNameToID map[string]uint
	listenerIDToName map[uint]string
	listenerMult     map[uint]float64
	listenerUsers    map[uint][]uint
	userListeners    map[uint][]uint
}

type connSample struct {
	upload   int64
	download int64
}

// userDelta is one tick's billable upload/download growth for a proxy user.
type userDelta struct {
	up, down int64
	epoch    int64
}

type nodeKey struct {
	uid, lid uint
	epoch    int64
}

type nodeDeltaAccum struct {
	up, down int64
	billed   userDelta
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
	c := NewCollector(db, "http://"+tmpl.ExternalController, "", svc, userSvc)
	c.secretProvider = mihomoConfig.ControllerSecret
	return c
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
	// Capture the cycle before polling. A reset while Mihomo is returning
	// the snapshot must also invalidate that in-flight sample.
	attr, err := c.loadAttribution()
	if err != nil {
		return err
	}
	idToName, identities := attr.idToName, attr.identities
	if c.secretProvider != nil && c.client != nil {
		c.client.SetSecret(c.secretProvider())
	}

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

	listenerNameToID := attr.listenerNameToID
	listenerIDToName := attr.listenerIDToName
	listenerMultMap := attr.listenerMult
	listenerUsers := attr.listenerUsers
	userListeners := attr.userListeners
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
		//  2) only if the identity is absent: single-user listener fallback
		//  3) if user known but node missing: sole bound listener for that user
		var proxyUserID *uint
		if uid, ok := resolveProxyUser(identities, inboundUser); ok {
			if listenerID == nil || slices.Contains(userListeners[uid], *listenerID) {
				proxyUserID = &uid
			}
		} else if listenerID != nil && strings.TrimSpace(inboundUser) == "" {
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

		if proxyUserID != nil {
			view.ProxyUserID = proxyUserID
			view.Username = idToName[*proxyUserID]
			epoch := identities.epochs[*proxyUserID]
			mult := 1.0
			if listenerID != nil {
				if m, ok := listenerMult[*listenerID]; ok {
					mult = m
				}
			}
			up, down := billable(deltaUp, mult), billable(deltaDown, mult)
			if listenerID != nil {
				nk := nodeKey{uid: *proxyUserID, lid: *listenerID, epoch: epoch}
				nd := tickNodes[nk]
				nd.up += deltaUp
				nd.down += deltaDown
				nd.billed.up += up
				nd.billed.down += down
				tickNodes[nk] = nd
			}
			d := userDeltas[*proxyUserID]
			d.epoch = epoch
			d.up += up
			d.down += down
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
		c.mergeUserDelta(uid, d)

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
		cur.billed.up += nd.billed.up
		cur.billed.down += nd.billed.down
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
		if nk.epoch != pendingUser[nk.uid].epoch || (nd.up == 0 && nd.down == 0) {
			continue
		}
		nodesByUser[nk.uid] = append(nodesByUser[nk.uid], NodeDelta{
			ListenerID: nk.lid, Up: nd.up, Down: nd.down, billed: &nd.billed,
		})
	}

	samples := make([]sampleWrite, 0, len(pendingUser))
	sampleMeta := make([]struct {
		uid   uint
		d     userDelta
		parts []NodeDelta
	}, 0, len(pendingUser))
	for uid, d := range pendingUser {
		parts := nodesByUser[uid]
		if d.up == 0 && d.down == 0 && len(parts) == 0 {
			continue
		}
		epoch := d.epoch
		samples = append(samples, sampleWrite{
			userID: uid, billedUp: d.up, billedDown: d.down,
			nodeParts: parts, online: true, epoch: &epoch,
		})
		sampleMeta = append(sampleMeta, struct {
			uid   uint
			d     userDelta
			parts []NodeDelta
		}{uid, d, parts})
	}
	if err := c.userSvc.addSampleBatch(samples); err != nil {
		log.Printf("traffic: record batch of %d samples failed: %v", len(samples), err)
		for _, meta := range sampleMeta {
			c.requeueUser(meta.uid, meta.d, meta.parts)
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
			if err := user.TouchFirstUse(c.db, uid); err != nil && err != gorm.ErrRecordNotFound {
				log.Printf("traffic: first use for user %d failed: %v", uid, err)
			}
		}
	}
	if err := c.userSvc.MarkOffline(activeUserIDs); err != nil {
		return fmt.Errorf("update online status: %w", err)
	}
	return nil
}

// mergeUserDelta runs under c.mu. Never mix pending byte counts from
// different cycles, even if a failed earlier flush races a fresh sample.
func (c *Collector) mergeUserDelta(uid uint, d userDelta) bool {
	cur := c.pendingUser[uid]
	if cur.epoch > d.epoch {
		return false
	}
	if cur.epoch == d.epoch {
		d.up += cur.up
		d.down += cur.down
	}
	c.pendingUser[uid] = d
	return true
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
	if !c.mergeUserDelta(uid, d) {
		return
	}
	for _, p := range parts {
		if p.ListenerID == 0 {
			continue
		}
		nk := nodeKey{uid: uid, lid: p.ListenerID, epoch: d.epoch}
		nd := c.pendingNodes[nk]
		nd.up += p.Up
		nd.down += p.Down
		up, down := p.billedBytes()
		nd.billed.up += up
		nd.billed.down += down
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
		return mediumSampleInterval
	default:
		return idleSampleInterval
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

func (c *Collector) loadAttribution() (*attributionSnapshot, error) {
	gen := database.AttributionGeneration()
	c.attrMu.Lock()
	if c.attribution != nil && c.attribution.generation == gen {
		snap := c.attribution
		c.attrMu.Unlock()
		return snap, nil
	}
	c.attrMu.Unlock()

	idToName, identities, err := c.loadUserIdentities()
	if err != nil {
		return nil, fmt.Errorf("load proxy user identities: %w", err)
	}
	listenerNameToID, listenerIDToName, listenerMult, err := c.loadListeners()
	if err != nil {
		return nil, fmt.Errorf("load listeners: %w", err)
	}
	listenerUsers, err := c.loadListenerUsers()
	if err != nil {
		return nil, fmt.Errorf("load listener users: %w", err)
	}
	snap := &attributionSnapshot{
		generation:       database.AttributionGeneration(),
		idToName:         idToName,
		identities:       identities,
		listenerNameToID: listenerNameToID,
		listenerIDToName: listenerIDToName,
		listenerMult:     listenerMult,
		listenerUsers:    listenerUsers,
		userListeners:    invertListenerUsers(listenerUsers),
	}
	if snap.generation == gen {
		c.attrMu.Lock()
		c.attribution = snap
		c.attrMu.Unlock()
	}
	return snap, nil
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

// Exact usernames must never be overwritten by a folded name. A zero ID
// marks an ambiguous alias, including UUIDs with the same compact form.
type userIdentityIndex struct {
	names, folded, uuids map[string]uint
	epochs               map[uint]int64
}

func addIdentity(m map[string]uint, key string, id uint) {
	if key == "" {
		return
	}
	if prev, found := m[key]; found && prev != id {
		m[key] = 0
		return
	}
	m[key] = id
}

func resolveProxyUser(index userIdentityIndex, inboundUser string) (uint, bool) {
	key := strings.TrimSpace(inboundUser)
	lower := strings.ToLower(key)
	uid, named := index.names[key]
	uuid, byUUID := index.uuids[strings.ReplaceAll(lower, "-", "")]
	if !named {
		uid, named = index.folded[lower]
	}
	if byUUID {
		if named && uid != uuid {
			return 0, false
		}
		return uuid, uuid != 0
	}
	return uid, uid != 0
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

// loadUserIdentities indexes the names and UUIDs reported by Mihomo.
func (c *Collector) loadUserIdentities() (map[uint]string, userIdentityIndex, error) {
	var rows []struct {
		ID           uint
		Username     string
		UUID         string
		TrafficEpoch int64
	}
	if err := c.db.Model(&models.ProxyUser{}).Select("id, username, uuid, traffic_epoch").Find(&rows).Error; err != nil {
		return nil, userIdentityIndex{}, err
	}
	idToName := make(map[uint]string, len(rows))
	index := userIdentityIndex{
		names:  make(map[string]uint, len(rows)),
		folded: make(map[string]uint, len(rows)),
		uuids:  make(map[string]uint, len(rows)),
		epochs: make(map[uint]int64, len(rows)),
	}
	for _, r := range rows {
		idToName[r.ID] = r.Username
		index.epochs[r.ID] = r.TrafficEpoch
		name := strings.TrimSpace(r.Username)
		addIdentity(index.names, name, r.ID)
		addIdentity(index.folded, strings.ToLower(name), r.ID)
		uuid := strings.ToLower(strings.TrimSpace(r.UUID))
		addIdentity(index.uuids, strings.ReplaceAll(uuid, "-", ""), r.ID)
	}
	return idToName, index, nil
}
