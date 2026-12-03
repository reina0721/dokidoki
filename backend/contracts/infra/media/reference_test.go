package media

import "testing"

func TestIndependentReadersUseExactLocatorBytes(t *testing.T) {
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if Fingerprint("abc") != want || Fingerprint("ABC") == want || Fingerprint("abc ") == want {
		t.Fatal("asset identity no longer matches exact UTF-8 bytes")
	}
}
