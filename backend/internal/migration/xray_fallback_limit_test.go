package migration

import (
	"io"
	"runtime"
	"strings"
	"testing"
)

type zeroReader struct {
	remaining int64
}

func (z *zeroReader) Read(p []byte) (int, error) {
	if z.remaining <= 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > z.remaining {
		p = p[:z.remaining]
	}
	for i := range p {
		p[i] = 'A'
	}
	z.remaining -= int64(len(p))
	return len(p), nil
}

func TestParseWithTempDirDoesNotReadLargeJunkIntoHeap(t *testing.T) {
	const payloadSize = 32 << 20 // 32 MiB non-archive payload

	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	_, err := ParseWithTempDir(&zeroReader{remaining: payloadSize}, t.TempDir())
	if err == nil {
		t.Fatal("expected error for non-archive junk payload, got nil")
	}

	runtime.ReadMemStats(&after)
	allocDelta := after.TotalAlloc - before.TotalAlloc
	t.Logf("32 MiB junk upload TotalAlloc delta = %d bytes (%.2f MiB), err = %v",
		allocDelta, float64(allocDelta)/(1<<20), err)
	if allocDelta > 8<<20 {
		t.Fatalf("excessive heap allocation on junk upload: %d bytes (%.2f MiB), want <= 8 MiB",
			allocDelta, float64(allocDelta)/(1<<20))
	}
}

func TestParseWithTempDirStillImportsSmallXrayJSON(t *testing.T) {
	const xrayJSON = `{
  "inbounds": [
    {
      "tag": "vless-in",
      "listen": "0.0.0.0",
      "port": 443,
      "protocol": "vless",
      "settings": {
        "clients": [
          {"id": "11111111-1111-1111-1111-111111111111", "email": "alice@example.com"}
        ],
        "decryption": "none"
      },
      "streamSettings": {"network": "tcp"}
    }
  ]
}`
	snap, err := ParseWithTempDir(strings.NewReader(xrayJSON), t.TempDir())
	if err != nil {
		t.Fatalf("expected small Xray JSON to parse, got error: %v", err)
	}
	if snap == nil || len(snap.Users) == 0 {
		t.Fatalf("expected parsed Xray snapshot with users, got %+v", snap)
	}
}
