package migraterouting

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kazeyukiro/3m-ui/backend/internal/migration"
	mihomoConfig "github.com/kazeyukiro/3m-ui/backend/internal/mihomo/config"
	"gorm.io/gorm"
)

var builtinTargets = map[string]bool{
	"DIRECT": true, "REJECT": true, "REJECT-DROP": true,
	"PASS": true, "COMPATIBLE": true, "GLOBAL": true,
}

// ApplyMigrationRouting merges translated outbounds, policy groups and
// server-side routing rules into the panel's server-routing settings.
// Existing entries are preserved; colliding names receive the conflict suffix.
func ApplyMigrationRouting(db *gorm.DB, snap *migration.Snapshot, suffix string, res *migration.Result) error {
	if len(snap.Outbounds) == 0 && len(snap.Routing) == 0 {
		return nil
	}
	if suffix == "" {
		suffix = "_imported"
	}
	sr, err := mihomoConfig.GetServerRouting(db)
	if err != nil {
		return fmt.Errorf("read server routing: %w", err)
	}
	taken := make(map[string]struct{})
	existingTargets := make(map[string]bool)
	for k := range builtinTargets {
		existingTargets[k] = true
	}
	for _, p := range sr.Proxies {
		taken[strings.ToLower(p.Name)] = struct{}{}
		existingTargets[p.Name] = true
	}
	for _, g := range sr.Groups {
		taken[strings.ToLower(g.Name)] = struct{}{}
		existingTargets[g.Name] = true
	}

	// Pass 1: allocate final names for every imported outbound/group so group
	// members and rules can be rewritten regardless of declaration order.
	type plannedEntry struct {
		src  migration.ParsedOutbound
		name string
	}
	plans := make([]plannedEntry, 0, len(snap.Outbounds))
	renamed := make(map[string]string)
	importedNames := make(map[string]bool)
	for _, ob := range snap.Outbounds {
		name, changed := uniqueMigrationName(ob.Name, taken, suffix)
		if name == "" {
			continue
		}
		if changed {
			renamed[ob.Name] = name
			res.Renamed = append(res.Renamed, fmt.Sprintf("outbound/group %q -> %q", ob.Name, name))
		}
		plans = append(plans, plannedEntry{src: ob, name: name})
		importedNames[name] = true
		existingTargets[name] = true
	}

	// Pass 2: append proxies and groups with rewritten member references.
	for _, pl := range plans {
		ob := pl.src
		switch ob.Kind {
		case "proxy":
			var entry mihomoConfig.ProxyEntry
			if err := json.Unmarshal([]byte(ob.Config), &entry); err != nil {
				snap.ConversionLog = append(snap.ConversionLog, fmt.Sprintf("NOTE proxy %q decode failed: %v", ob.Name, err))
				continue
			}
			entry.Name = pl.name
			sr.Proxies = append(sr.Proxies, entry)
			res.OutboundsCreated++
			snap.ConversionLog = append(snap.ConversionLog, fmt.Sprintf("IMPORT proxy %q -> %q (%s)", ob.Name, pl.name, entry.Type))
		case "group":
			members := make([]string, 0, len(ob.Proxies))
			for _, m := range ob.Proxies {
				if to, ok := renamed[m]; ok {
					members = append(members, to)
				} else if existingTargets[m] || importedNames[m] {
					members = append(members, m)
				} else {
					note := fmt.Sprintf("group %q dropped missing member %q", pl.name, m)
					snap.ConversionLog = append(snap.ConversionLog, "NOTE "+note)
					res.Warnings = append(res.Warnings, note)
				}
			}
			if len(members) == 0 {
				snap.ConversionLog = append(snap.ConversionLog, fmt.Sprintf("NOTE group %q skipped: no resolvable members", pl.name))
				continue
			}
			typ := ob.Type
			if typ == "" {
				typ = "select"
			}
			sr.Groups = append(sr.Groups, mihomoConfig.GroupEntry{
				Name: pl.name, Type: typ, Proxies: members,
			})
			res.OutboundsCreated++
			snap.ConversionLog = append(snap.ConversionLog, fmt.Sprintf("IMPORT group %q -> %q (%s)", ob.Name, pl.name, typ))
		}
	}

	if len(snap.Routing) > 0 {
		seen := make(map[string]struct{})
		for _, r := range sr.Rules {
			seen[strings.TrimSpace(r)] = struct{}{}
		}
		var normal, matchTail []string
		for _, line := range snap.Routing {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := strings.Split(line, ",")
			if len(parts) >= 2 {
				last := strings.TrimSpace(parts[len(parts)-1])
				if to, ok := renamed[last]; ok {
					parts[len(parts)-1] = to
					line = strings.Join(parts, ",")
				}
			}
			if _, dup := seen[line]; dup {
				continue
			}
			seen[line] = struct{}{}
			if strings.HasPrefix(strings.ToUpper(line), "MATCH,") {
				matchTail = append(matchTail, line)
			} else {
				normal = append(normal, line)
				res.RulesCreated++
			}
		}
		existingTail := make([]string, 0, 1)
		existingBody := make([]string, 0, len(sr.Rules))
		for _, r := range sr.Rules {
			if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(r)), "MATCH,") {
				existingTail = append(existingTail, r)
			} else {
				existingBody = append(existingBody, r)
			}
		}
		sr.Rules = append(existingBody, normal...)
		sr.Rules = append(sr.Rules, matchTail...)
		sr.Rules = append(sr.Rules, existingTail...)
		if len(sr.Rules) == 0 {
			sr.Rules = []string{"MATCH,DIRECT"}
		}
	}
	if err := mihomoConfig.SaveServerRouting(db, sr); err != nil {
		return fmt.Errorf("save server routing: %w", err)
	}
	return nil
}

func uniqueMigrationName(base string, taken map[string]struct{}, suffix string) (string, bool) {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "imported"
	}
	if _, ok := taken[strings.ToLower(base)]; !ok {
		taken[strings.ToLower(base)] = struct{}{}
		return base, false
	}
	for i := 0; i < 1000; i++ {
		candidate := base + suffix
		if i > 0 {
			candidate = fmt.Sprintf("%s%s%d", base, suffix, i+1)
		}
		if _, ok := taken[strings.ToLower(candidate)]; !ok {
			taken[strings.ToLower(candidate)] = struct{}{}
			return candidate, true
		}
	}
	return "", false
}
