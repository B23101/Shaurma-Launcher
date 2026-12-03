package localhttp

import "testing"

func TestHostAllowed(t *testing.T) {
	if !HostAllowed("127.0.0.1:5000", 5000) || !HostAllowed("localhost:5000", 5000) {
		t.Fatal("loopback-хост має бути дозволений")
	}
	if HostAllowed("evil.example:5000", 5000) || HostAllowed("127.0.0.1:5001", 5000) {
		t.Fatal("чужий хост/порт має бути відхилений")
	}
}
