package tool

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"testing"

	hosttrust "github.com/birdtable/gragas/internal/host/trust"
)

// noCertsName is a new name, at each call, for the file below a held run's
// Home that the run is told holds its certificates, so no run meets the file
// of another in a Home they share.
func noCertsName() string { return "no-certs-" + rand.Text() + ".pem" }

// noCertificate is what that file holds: one certificate that is good for no
// server. A file of no certificate at all is an error to the programs that
// read it. Its name constraints, marked critical, permit the DNS name invalid
// alone and exclude every IPv4 and IPv6 address, so it answers for no server
// whoever held its key, which was never written. It is public text, made once;
// the engine makes no key and parses none.
const noCertificate = `-----BEGIN CERTIFICATE-----
MIIByjCCAXCgAwIBAgIBATAKBggqhkjOPQQDAjAkMSIwIAYDVQQDExlubyBjZXJ0
aWZpY2F0ZSBpcyB0cnVzdGVkMCAXDTAwMDEwMTAwMDAwMFoYDzk5OTkwMTAxMDAw
MDAwWjAkMSIwIAYDVQQDExlubyBjZXJ0aWZpY2F0ZSBpcyB0cnVzdGVkMFkwEwYH
KoZIzj0CAQYIKoZIzj0DAQcDQgAE9mubIpRkBvhYnayJL+rBDCG0lzfVtb1agSM6
iYC+v5FfYcy89/PChj0qnxZhMub6935TPlDaFQiNBafA+rUlsqOBkDCBjTAOBgNV
HQ8BAf8EBAMCAgQwDwYDVR0TAQH/BAUwAwEB/zAdBgNVHQ4EFgQU5EXiXKE64737
W2OVkbbbkHtzKDswSwYDVR0eAQH/BEEwP6ALMAmCB2ludmFsaWShMDAKhwgAAAAA
AAAAADAihyAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAADAKBggqhkjO
PQQDAgNIADBFAiA4tZmUaRquhKggxLhnvRZI9ukrfiILTIxSw5PTuP+omwIhAMKn
g9eFFpWeO/YJU0vMkR4lIroaNO/ZR21tRWh+LGeO
-----END CERTIFICATE-----
`

// giveCerts writes a held run's certificate file, certs below its Home h,
// and answers the call that removes it. A run with no block has none, and
// neither has the start check's (launch.noCerts): its probe reads none, and
// it has no Home to write one to. Every other held run with no Home is refused,
// as one whose file cannot be written is.
func (t *Tool) giveCerts(l launch, h, certs string) (drop func(), err error) {
	if l.hold == nil || l.noCerts {
		return func() {}, nil
	}
	remove, err := writeNoCerts(h, certs)
	if err != nil {
		return func() {}, refused(l.heldRun()+" could not be given its certificate file in its Home "+hosttrust.Quote(h)+": "+err.Error(),
			"give the home a folder this account can write")
	}
	return func() {
		// a tool may empty its own Home: a file that is gone needs no report
		if err := remove(); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.report(fmt.Sprintf("the held run of %s left its certificate file: %v", l.name, err))
		}
	}, nil
}

// certsName is the name of a held run's certificate file below its Home.
func (t *Tool) certsName() string {
	if t.certs != nil && testing.Testing() {
		return t.certs()
	}
	return noCertsName()
}
