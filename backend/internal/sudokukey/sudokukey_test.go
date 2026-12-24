package sudokukey

import "testing"

// Vectors from `mihomo generate sudoku-v2-keypair` and `sudoku-v2-user` (v1.19.36).
func TestSudokuKeyUpstreamVectors(t *testing.T) {
	if got, err := PublicKey("cXL3h_bODw_Y-JbkH-ZPltVnqIG1zJ1mYIGIktgrSIs"); err != nil || got != "ZdaNEiBMeqKS7JNdh78ovRGTS9vWdTP0x-PKpSBbEkY" {
		t.Fatalf("server PublicKey = %q, %v", got, err)
	}
	if got, err := Credential("d4fxQKJGj107qGADlQJmf3dNA2q9OWGFi4xxkOmJd1g"); err != nil || got != "ZgytRwLElOEv0wZIEFRBkthY5ln3eSSQPRZoyKM8NGklwm4sGurVNg" {
		t.Fatalf("user Credential = %q, %v", got, err)
	}
	if got, err := Credential("ZlBWv0s-53W8ZPiyW4KWIO-RNr53Ov-bIMFMFiCHHyI"); err != nil || got != "yFJI9nfPcfxO6QwGptWyOqHMaR13TjKmJ-y6mRLH6mhJyxCPla22dw" {
		t.Fatalf("user2 Credential = %q, %v", got, err)
	}
	if !IsPrivateKey("d4fxQKJGj107qGADlQJmf3dNA2q9OWGFi4xxkOmJd1g") || IsPrivateKey("ZgytRwLElOEv0wZIEFRBkthY5ln3eSSQPRZoyKM8NGklwm4sGurVNg") {
		t.Fatalf("IsPrivateKey length checks wrong")
	}
	if !IsCredential("ZgytRwLElOEv0wZIEFRBkthY5ln3eSSQPRZoyKM8NGklwm4sGurVNg") || IsCredential("d4fxQKJGj107qGADlQJmf3dNA2q9OWGFi4xxkOmJd1g") {
		t.Fatalf("IsCredential length checks wrong")
	}
	priv, pub, err := GenerateKey()
	if err != nil || !IsPrivateKey(priv) || !IsPrivateKey(pub) {
		// pub is a 32-byte X25519 public key, also 32-byte base64url; verify priv != pub and credential round-trip.
		t.Fatalf("GenerateKey failed: %v", err)
	}
	if priv == pub {
		t.Fatalf("private and public keys must differ")
	}
	cred, err := Credential(priv)
	if err != nil || !IsCredential(cred) {
		t.Fatalf("Credential(generated) invalid: %q %v", cred, err)
	}
}
