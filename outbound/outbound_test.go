package outbound

import "testing"

func TestOnlyPublicAddressesAreReached(t *testing.T) {
	for _, address := range []string{
		"127.0.0.1:443", "10.0.0.8:80", "169.254.169.254:80", "100.64.0.1:80", "0.0.0.0:80", "[::1]:443", "[::ffff:10.0.0.8]:80", "[fd00::1]:443",
	} {
		if publicOnly("tcp", address, nil) == nil {
			t.Errorf("%s was allowed", address)
		}
	}
	if err := publicOnly("tcp", "93.184.215.14:443", nil); err != nil {
		t.Errorf("a public address was refused: %v", err)
	}
}
