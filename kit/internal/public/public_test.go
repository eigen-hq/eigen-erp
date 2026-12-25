package public

import (
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestIs(t *testing.T) {
	for ip, want := range map[string]bool{
		"93.184.216.34": true, "2a01:4f8::1": true, "::ffff:93.184.216.34": true, "64:ff9b::5db8:d822": true,
		"10.43.153.149": false, "192.168.1.1": false, "172.16.0.9": false, "100.100.1.1": false, "198.18.0.7": false, "192.0.0.8": false, "250.1.2.3": false,
		"127.0.0.1": false, "169.254.169.254": false, "0.0.0.0": false, "0.1.2.3": false, "255.255.255.255": false, "224.0.0.1": false,
		"::1": false, "::": false, "fd00::1": false, "fe80::1": false, "fe80::1%eth0": false, "ff02::1": false, "fec0::1": false,
		// An address inside, written into one that looks as if it were outside.
		"::ffff:10.0.0.1": false, "::10.0.0.1": false, "64:ff9b::a00:1": false, "64:ff9b:1::a00:1": false, "2002:a00:1::1": false, "2001:0:1::5": false,
	} {
		if got := Is(netip.MustParseAddr(ip)); got != want {
			t.Errorf("%s: %v", ip, got)
		}
	}
}

func TestDialer(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if c, err := Dialer(time.Second, nil).DialContext(t.Context(), "tcp", l.Addr().String()); !errors.Is(err, ErrInside) {
		t.Errorf("it connected to %v: %v", c, err)
	}
}
