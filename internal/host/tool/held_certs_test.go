package tool_test

import (
	"bytes"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/trust/trusttest"
	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/go-testkit/fake"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// certFile is the variable that names the file of a program's certificates.
const certFile = "SSL_CERT_FILE"

// certStep is a Tool and the step of a program that does steps, behind the
// block unless open, in a project of its own.
func certStep(t *testing.T, cfg tool.Config, open bool, steps ...fake.Step) (*tool.Tool, plugin.Scope, string) {
	t.Helper()
	root := private(t)
	prog := filepath.ToSlash(configtest.OwnSteps().Program(t, private(t), "lint-a", answering(steps...)...))
	cfg.Paths = map[string]map[string]string{root: {"lint-a@1.2.3": prog}}
	cfg.Path, cfg.Lang, cfg.VersionWait, cfg.Self = pathFolder(), "C", versionWait, self(t)
	s := stepScope(t, root, false)
	if !open {
		s.Floor, s.Scratch.Level = plugin.LevelSandboxed, model.Sandboxed
	}
	return tool.New(cfg), s, root
}

// TestAHeldRunIsToldOfACertificateNoServerAnswersTo: behind the block a tool
// is told that its certificates are in a file below the run's Home, of a new
// name at each run, that holds the one fixed certificate while the tool runs
// and is gone after it, whatever a grant's cache variable of the same name
// says. A run with no block is told nothing. lychee, among others, ends at its
// start when it finds no certificate, though it is to reach no server; this
// test starts no such tool: it holds what a run is told.
// Risk: a tool that reads the machine's certificates never runs behind the
// block, or is given certificates that a server could answer to.
// Planted: the variable left out (each held row red); it given before the
// cache variables (the cache row red); it given to every run (the last row
// red); other text written to the file (each held row red).
func TestAHeldRunIsToldOfACertificateNoServerAnswersTo(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ ownHome, cached, open bool }{
		"a home of the run's own":        {ownHome: true},
		"the settings' home":             {},
		"a grant's cache variable names": {ownHome: true, cached: true},
		"a run with no block":            {ownHome: true, open: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var cfg tool.Config
			if !c.ownHome {
				cfg.Home = private(t)
				filestest.WriteFile(t, cfg.Home+"/of-before", []byte("of before"))
			}
			if c.cached {
				cfg.Cache = private(t) + "/tools"
			}
			tl, s, root := certStep(t, cfg, c.open, configtest.NamedFile(certFile))
			if c.cached {
				held := s
				s = cached(t, root, "1.0.0")
				s.Floor, s.Scratch = held.Floor, held.Scratch
				s.Manifest.Programs[0].Found.CacheVars = []string{certFile}
			}
			run := bind(t, tl, s)
			told := func() (string, string) {
				res, err := stepRunOf(t, run)
				if err != nil {
					t.Fatalf("the step: %v", err)
				}
				at, body, _ := strings.Cut(text(t, res.Stdout), "\n")
				return at, body
			}
			at, body := told()
			if c.open {
				if at != "unset" {
					t.Errorf("a run with no block is given %s = %q; want none", certFile, at)
				}
				return
			}
			h := heldTo(t, s.Scratch.Dir)
			if len(h.ReadWrite) < 2 {
				t.Fatalf("read-write = %q; want the scratch folder, then the Home", h.ReadWrite)
			}
			if home := h.ReadWrite[1]; !filepath.IsAbs(at) || at == home || !beneath(home, at) {
				t.Errorf("%s = %q; want a file below the Home %s", certFile, at, home)
			}
			if body != tool.NoCertificate {
				t.Errorf("the file holds %q; want the fixed certificate", body)
			}
			if fileThere(at) {
				t.Errorf("%s is there after its run; want it removed", at)
			}
			if !c.ownHome {
				// the tool writes nothing, so nothing is left beside the file put
				// there before the runs
				if left := filestest.Files(t, cfg.Home); len(left) != 1 {
					t.Errorf("the Home holds %q after a run; want the one file of before", left)
				}
			}
			if again, _ := told(); again == at {
				t.Errorf("a second run is told %q again", again)
			}
		})
	}
}

// TestTheCertificateOfAHeldRunIsGoodForNoServer: the embedded text is one
// certificate and nothing after it, of the fixed subject, with critical name
// constraints that permit the DNS name invalid alone and exclude every
// address.
// Risk: whoever held its key answers as a server to a tool that trusts it.
// Planted: a certificate without the constraints in its place (red).
func TestTheCertificateOfAHeldRunIsGoodForNoServer(t *testing.T) {
	t.Parallel()
	block, rest := pem.Decode([]byte(tool.NoCertificate))
	if block == nil || block.Type != "CERTIFICATE" || len(rest) != 0 {
		t.Fatalf("the text is %q; want one certificate and nothing after it", tool.NoCertificate)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("the certificate: %v", err)
	}
	if got := cert.Subject.String(); got != "CN=no certificate is trusted" {
		t.Errorf("subject = %q; want the fixed one", got)
	}
	// 2.5.29.30 is the name constraints of RFC 5280
	if !slices.ContainsFunc(cert.Extensions, func(e pkix.Extension) bool { return e.Id.String() == "2.5.29.30" && e.Critical }) {
		t.Error("it has no name constraints marked critical")
	}
	if got := cert.PermittedDNSDomains; !slices.Equal(got, []string{"invalid"}) {
		t.Errorf("permitted DNS names = %q; want invalid alone", got)
	}
	var excluded []string
	for _, n := range cert.ExcludedIPRanges {
		excluded = append(excluded, n.String())
	}
	if want := []string{"0.0.0.0/0", "::/0"}; !slices.Equal(excluded, want) {
		t.Errorf("excluded addresses = %q; want %q", excluded, want)
	}
}

// TestAHeldRunWritesItsCertificateOverNothing: a file or a link already at the
// name of a run's certificate file, in a Home runs share, is neither followed
// nor overwritten, and neither is it removed: the run is refused and no tool
// is started.
// Risk: a link an earlier tool left has gragas write where the link leads.
// Planted: the file opened without O_EXCL (the file row red; the link row
// stays green, as confine.Open follows no link).
func TestAHeldRunWritesItsCertificateOverNothing(t *testing.T) {
	t.Parallel()
	testenv.Links(t)
	for name, link := range map[string]bool{"a file": false, "a link": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			home, mark := private(t), private(t)+"/ran"
			tl, s, _ := certStep(t, tool.Config{Home: home}, false, fake.WriteFile(mark, "x"))
			tool.CertsIn(tl, "taken.pem")
			kept := home + "/taken.pem"
			if link {
				kept = private(t) + "/elsewhere"
			}
			if err := os.WriteFile(kept, []byte("as it was"), 0o600); err != nil {
				t.Fatal(err)
			}
			if link {
				testenv.Link(t, kept, home+"/taken.pem")
			}
			_, err := stepRunOf(t, bind(t, tl, s))
			if !errors.Is(err, port.ErrRefused) || !strings.Contains(err.Error(), "certificate file") {
				t.Errorf("the step: %v; want it refused for its certificate file", err)
			}
			if fileThere(mark) {
				t.Error("the tool was started")
			}
			if b, err := os.ReadFile(kept); err != nil || string(b) != "as it was" {
				t.Errorf("%s holds %q, %v; want it as it was", kept, b, err)
			}
			if !fileThere(home + "/taken.pem") {
				t.Error("what was at the name is gone")
			}
		})
	}
}

// TestAHeldRunWhoseHomeTakesNoFileIsRefused: a Home that can't be written
// refuses the run, which says why, and starts no tool.
// Risk: a tool behind the block is started with a file that is not there.
// Planted: the fault of the write dropped (red).
func TestAHeldRunWhoseHomeTakesNoFileIsRefused(t *testing.T) {
	t.Parallel()
	home, mark := private(t), private(t)+"/ran"
	tl, s, _ := certStep(t, tool.Config{Home: home}, false, fake.AppendFile(mark, "x"))
	run := bind(t, tl, s)
	if _, err := stepRunOf(t, run); err != nil {
		t.Fatalf("the step of a Home that takes files: %v", err)
	}
	ran, err := os.ReadFile(mark)
	if err != nil {
		t.Fatal(err)
	}
	trusttest.DenyWrite(t, home)
	_, err = stepRunOf(t, run)
	if !errors.Is(err, port.ErrRefused) || !strings.Contains(err.Error(), "certificate file") {
		t.Errorf("the step: %v; want it refused for its certificate file", err)
	}
	if again, err := os.ReadFile(mark); err != nil || !bytes.Equal(again, ran) {
		t.Errorf("the mark holds %q, %v; want %q, the tool not started again", again, err, ran)
	}
	// the refusal holds the words of the write's fault and does not wrap it
	if _, err := tool.WriteNoCerts(home, "other.pem"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("the write of the file: %v; want it denied", err)
	}
}

// TestOnlyTheStartChecksRunGoesWithoutACertificateFile: a held run that is not
// the start check's, and has no Home, is refused and its tool is not started.
// Risk: a tool is started behind the block with no certificate file.
// Planted: a run goes without the file when its Home is "" and not by the
// start check's mark (red).
func TestOnlyTheStartChecksRunGoesWithoutACertificateFile(t *testing.T) {
	t.Parallel()
	dir := private(t)
	mark := dir + "/ran"
	prog := filepath.ToSlash(configtest.OwnSteps().Program(t, private(t), "lint-a", fake.WriteFile(mark, "x")))
	tl := tool.New(tool.Config{Path: pathFolder(), Lang: "C", Self: self(t)})
	_, err := tool.HeldStartOf(tl, t.Context(), prog, []string{dir}, []string{dir})
	if !errors.Is(err, port.ErrRefused) || !strings.Contains(err.Error(), "certificate file") {
		t.Errorf("the run: %v; want it refused for its certificate file", err)
	}
	if fileThere(mark) {
		t.Error("the tool was started")
	}
}
