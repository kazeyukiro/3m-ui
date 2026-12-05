package converter

import (
	"strings"
	"testing"

	"github.com/kazeyukiro/3m-ui/backend/internal/database/models"
	"github.com/kazeyukiro/3m-ui/backend/internal/user"
)

// A 2022 multi-user listener keeps the server PSK in `password` and one PSK
// per subscriber in `users`. Clients must authenticate with
// "serverPSK:userPSK". The subscription used to emit the server PSK alone, so
// every mihomo/clash consumer (and anything converted from it, e.g. sub-store
// → Loon) failed the handshake while the panel's own Loon export worked.
func TestListenerToProxiesSS2022MultiUserUsesUserPSK(t *testing.T) {
	l := models.Listener{
		Name:     "ss-2022",
		Protocol: "shadowsocks",
		Port:     "21003",
		Config:   `{"cipher":"2022-blake3-aes-128-gcm","password":"wt65X5FRH/esfYyHxOOvzg==","users":{"alice":"autm6tb1cR6KtyBfxKMOQ=="}}`,
	}
	creds := []user.Credential{{Username: "alice", Password: "panel-pw"}}
	proxies, err := listenerToProxies(l, "1.2.3.4", creds)
	if err != nil {
		t.Fatal(err)
	}
	if len(proxies) != 1 {
		t.Fatalf("expected 1 proxy, got %d", len(proxies))
	}
	want := "wt65X5FRH/esfYyHxOOvzg==:autm6tb1cR6KtyBfxKMOQ=="
	if got := proxies[0]["password"]; got != want {
		t.Fatalf("password = %v, want serverPSK:userPSK (%s)", got, want)
	}
}

// Legacy AEAD multi-user has no server PSK: the client uses the user PSK.
func TestListenerToProxiesSSAEADMultiUserUsesUserPSK(t *testing.T) {
	l := models.Listener{
		Name:     "ss-aead",
		Protocol: "shadowsocks",
		Port:     "443",
		Config:   `{"cipher":"aes-128-gcm","users":{"alice":"alice-uPSK","bob":"bob-uPSK"}}`,
	}
	proxies, err := listenerToProxies(l, "1.2.3.4", []user.Credential{{Username: "alice", Password: "panel-pw"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := proxies[0]["password"]; got != "alice-uPSK" {
		t.Fatalf("password = %v, want the user PSK", got)
	}
}

// A listener without a users map keeps the historical single-password path.
func TestListenerToProxiesSSWithoutUsersKeepsConfigSecret(t *testing.T) {
	l := models.Listener{
		Name:     "ss-plain",
		Protocol: "shadowsocks",
		Port:     "443",
		Config:   `{"cipher":"2022-blake3-aes-128-gcm","password":"only-one-psk"}`,
	}
	proxies, err := listenerToProxies(l, "1.2.3.4", []user.Credential{{Username: "alice", Password: "panel-pw"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := proxies[0]["password"]; got != "only-one-psk" {
		t.Fatalf("password = %v, want the config secret", got)
	}
}

// A listener whose users key differs from the panel account name still has
// exactly one subscriber, so the export must resolve it by position instead
// of silently emitting the server PSK alone (clients then failed to
// authenticate with no visible reason).
func TestListenerToProxiesSS2022SingleUserMismatchedName(t *testing.T) {
	l := models.Listener{
		Name:     "ss-2022",
		Protocol: "shadowsocks",
		Port:     "21003",
		Config:   `{"cipher":"2022-blake3-aes-128-gcm","password":"srv-psk","users":{"ss-node-user":"u-psk"}}`,
	}
	creds := []user.Credential{{Username: "alice", Password: "panel-pw"}}
	proxies, err := listenerToProxies(l, "1.2.3.4", creds)
	if err != nil {
		t.Fatal(err)
	}
	if got := proxies[0]["password"]; got != "srv-psk:u-psk" {
		t.Fatalf("password = %v, want srv-psk:u-psk", got)
	}
}

// With several users and no name match the key is ambiguous. The export must
// keep the server PSK — never the panel account password, which no
// server-side SS account accepts.
func TestListenerToProxiesSSMultiUserAmbiguousKeepsServerPSK(t *testing.T) {
	l := models.Listener{
		Name:     "ss-2022",
		Protocol: "shadowsocks",
		Port:     "21003",
		Config:   `{"cipher":"2022-blake3-aes-128-gcm","password":"srv-psk","users":{"a":"a-psk","b":"b-psk"}}`,
	}
	creds := []user.Credential{{Username: "alice", Password: "panel-pw"}}
	proxies, err := listenerToProxies(l, "1.2.3.4", creds)
	if err != nil {
		t.Fatal(err)
	}
	if got := proxies[0]["password"]; got != "srv-psk" {
		t.Fatalf("password = %v, want the server PSK (never the panel password)", got)
	}
}

// docs/Node "VLESS Encryption" example: mode, rtt, padding and public keys are
// separate Loon arguments; the client string keeps them dot-joined.
func TestRenderLoonVLESSEncryption(t *testing.T) {
	n, err := parseShareURI("vless://52396e06-041a-4cc2-be5c-8525eb457809@vless.example.com:443" +
		"?encryption=mlkem768x25519plus.native.0rtt.100-111-1111.75-0-111.MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY" +
		"&security=reality&pbk=LgJ9bNTyUqBLFkDA12-QgEL7c1yQ1ztk-V1Q-3OLXSk&sid=164168844958a16d" +
		"&sni=www.example.com&type=xhttp&path=/xhttp&host=vless.example.com&alpn=h2&mode=stream-one#vless-enc")
	if err != nil {
		t.Fatal(err)
	}
	got := renderLoonNode(n)
	for _, want := range []string{
		"encryption-mode=native",
		"encryption-rtt=0rtt",
		"encryption-public-keys=MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY",
		"encryption-padding=100-111-1111.75-0-111",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("loon line missing %q:\n%s", want, got)
		}
	}
}

func TestRenderLoonVLESSEncryptionMultipleKeysNoPadding(t *testing.T) {
	n, err := parseShareURI("vless://uuid@h:443?encryption=mlkem768x25519plus.random.1rtt.KEY1ONEX25519.KEY2MLKEM&security=tls&sni=h&type=tcp#v")
	if err != nil {
		t.Fatal(err)
	}
	got := renderLoonNode(n)
	if !strings.Contains(got, "encryption-mode=random") || !strings.Contains(got, "encryption-rtt=1rtt") {
		t.Fatalf("mode/rtt missing:\n%s", got)
	}
	if !strings.Contains(got, "encryption-public-keys=KEY1ONEX25519.KEY2MLKEM") {
		t.Fatalf("keys not dot-joined:\n%s", got)
	}
	if strings.Contains(got, "encryption-padding") {
		t.Fatalf("padding must be omitted when the string has none:\n%s", got)
	}
}

func TestRenderLoonVLESSEncryptionNoneIsSilent(t *testing.T) {
	n, _ := parseShareURI("vless://uuid@h:443?encryption=none&security=tls&sni=h&type=tcp#v")
	if got := renderLoonNode(n); strings.Contains(got, "encryption-") {
		t.Fatalf("encryption=none must not emit any argument:\n%s", got)
	}
}
