package system

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/mod/semver"
)

type releaseInfo struct {
	TagName string `json:"tag_name"`
	Name    string `json:"name"`
	HTMLURL string `json:"html_url"`
	Body    string `json:"body"`
}

// release-pre.yml moves tag "pre" on each build and embeds the revision
// in both the release name and the panel version line.
var rollingVersion = regexp.MustCompile(`\bpre-[0-9a-f]{12}\b`)

func (r *releaseInfo) version() string {
	if r == nil {
		return ""
	}
	if r.TagName == "pre" {
		if v := rollingVersion.FindString(r.Name); v != "" {
			return v
		}
		return rollingVersion.FindString(r.Body)
	}
	return r.TagName
}

func installedChannel(dir, current string) string {
	if data, err := os.ReadFile(filepath.Join(dir, "CHANNEL")); err == nil {
		switch strings.TrimSpace(string(data)) {
		case "stable":
			return "stable"
		case "pre", "prerelease":
			return "pre"
		}
	}
	if current == "pre" || strings.HasPrefix(current, "pre-") || semver.Prerelease("v"+strings.TrimPrefix(current, "v")) != "" {
		return "pre"
	}
	return "stable"
}

func panelUpdateAvailable(channel, current, latest string) bool {
	if current == "" || current == "dev" || latest == "" {
		return false
	}
	if channel == "pre" {
		return rollingVersion.FindString(latest) == latest && current != latest
	}
	if channel != "stable" {
		return false
	}
	cur, next := "v"+strings.TrimPrefix(current, "v"), "v"+strings.TrimPrefix(latest, "v")
	return semver.IsValid(cur) && semver.IsValid(next) && semver.Prerelease(next) == "" && semver.Compare(next, cur) > 0
}

func updateSummary(current, currentChannel string, stable, pre *releaseInfo, stableErr, preErr error) map[string]any {
	latest := stable
	if currentChannel == "pre" {
		latest = pre
	}
	var latestNotes, latestURL, errMsg string
	if latest == nil {
		errMsg = "cannot determine current channel release"
		if stableErr != nil && preErr != nil {
			errMsg = "cannot reach GitHub API (both stable and pre queries failed)"
		}
	} else {
		latestNotes = latest.Body
		latestURL = latest.HTMLURL
	}
	latestTag := latest.version()
	updateAvailable := panelUpdateAvailable(currentChannel, current, latestTag)

	return map[string]any{
		"current_version":  current,
		"current_channel":  currentChannel,
		"target_channel":   currentChannel,
		"latest_version":   latestTag,
		"latest_stable":    stable.version(),
		"latest_pre":       pre.version(),
		"update_available": updateAvailable,
		"release_url":      latestURL,
		"release_notes":    latestNotes,
		"error":            errMsg,
	}
}
