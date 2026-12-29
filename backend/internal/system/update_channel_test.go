package system

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPanelUpdateChannel(t *testing.T) {
	dir := t.TempDir()
	stable := (&releaseInfo{TagName: "v1.10.0"}).version()
	pre := (&releaseInfo{TagName: "pre", Name: "Development build pre-0123456789ab"}).version()
	if stable != "v1.10.0" || pre != "pre-0123456789ab" {
		t.Fatal(stable, pre)
	}
	for _, tc := range []struct {
		current, channel, latest string
		want                     bool
	}{
		{"v1.10.0", "stable", stable, false}, {"v1.9.5", "stable", stable, true}, {"1.11.0", "stable", stable, false},
		{"v1.9.5", "stable", pre, false}, {"v1.9.5", "stable", "v2.0.0-beta", false}, {"dev", "stable", stable, false},
		{pre, "pre", pre, false}, {"pre-abcde1234567", "pre", pre, true}, {pre, "pre", "pre", false}, {pre, "pre", stable, false},
	} {
		if got := installedChannel(dir, tc.current); got != tc.channel || panelUpdateAvailable(got, tc.current, tc.latest) != tc.want {
			t.Errorf("channel=%s: %+v", got, tc)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "CHANNEL"), []byte("pre\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if installedChannel(dir, stable) != "pre" {
		t.Fatal("explicit pre channel ignored")
	}
}

func TestUpdateInfoNeverOffersTheOtherChannelImplicitly(t *testing.T) {
	stable := &releaseInfo{TagName: "v1.10.0", Body: "stable notes"}
	pre := &releaseInfo{TagName: "pre", Body: "Panel version: pre-0123456789ab"}
	got := updateSummary("v1.10.0", "stable", stable, pre, nil, nil)
	if got["target_channel"] != "stable" || got["update_available"] != false || got["latest_pre"] != "pre-0123456789ab" || got["release_notes"] != "stable notes" {
		t.Fatal(got)
	}
	got = updateSummary("v1.9.0", "stable", nil, pre, errors.New("offline"), nil)
	if got["target_channel"] != "stable" || got["latest_version"] != "" || got["update_available"] != false || got["error"] == "" {
		t.Fatal(got)
	}
	got = updateSummary("pre-0123456789ab", "pre", stable, pre, nil, nil)
	if got["target_channel"] != "pre" || got["update_available"] != false || got["latest_version"] != "pre-0123456789ab" {
		t.Fatal(got)
	}
}
