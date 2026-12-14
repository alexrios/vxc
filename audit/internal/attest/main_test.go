package attest

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const sampleReport = `{"version":1,"tool":"vxaudit","findings":[{"rule":"VXA001","message":"a < b"}]}`

func run(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Main(args, &out, &errBuf)
	return code, out.String() + errBuf.String()
}

func gitRepo(t *testing.T) (dir, commit string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir = t.TempDir()
	steps := [][]string{
		{"init", "-q"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init"},
		{"remote", "add", "origin", "https://user:secret@example.com/org/repo.git"},
	}
	for _, s := range steps {
		cmd := exec.Command("git", s...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", s, err, out)
		}
	}
	head, err := git(dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return dir, head
}

type fixture struct {
	dir, repo, commit, report, bundle string
}

func signed(t *testing.T) fixture {
	t.Helper()
	repo, commit := gitRepo(t)
	dir := t.TempDir()
	f := fixture{dir: dir, repo: repo, commit: commit, report: filepath.Join(dir, "report.json"), bundle: filepath.Join(dir, "bundle.json")}
	if err := os.WriteFile(f.report, []byte(sampleReport), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := run(t, "keygen", "-out", dir); code != 0 {
		t.Fatalf("keygen = %d %s", code, out)
	}
	if code, out := run(t, "sign", "-key", filepath.Join(dir, keyFile), "-report", f.report, "-out", f.bundle, "-repo", repo); code != 0 {
		t.Fatalf("sign = %d %s", code, out)
	}
	return f
}

func (f fixture) verify(t *testing.T, extra ...string) (int, string) {
	t.Helper()
	args := append([]string{"verify", "-pub", filepath.Join(f.dir, pubFile), f.bundle}, extra...)
	return run(t, args...)
}

func TestKeygenModes(t *testing.T) {
	dir := t.TempDir()
	if code, out := run(t, "keygen", "-out", dir); code != 0 {
		t.Fatalf("keygen = %d %s", code, out)
	}
	st, err := os.Stat(filepath.Join(dir, keyFile))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("key mode = %v err=%v, want 0600", st.Mode().Perm(), err)
	}
	if _, err := os.Stat(filepath.Join(dir, pubFile)); err != nil {
		t.Error(err)
	}
}

func TestSignVerifyRoundtrip(t *testing.T) {
	f := signed(t)
	code, out := f.verify(t, "-commit", f.commit)
	if code != 0 || !strings.HasPrefix(out, "OK ") {
		t.Fatalf("verify = %d %q", code, out)
	}
	data, err := os.ReadFile(f.bundle)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "secret") {
		t.Error("bundle leaks credentials")
	}
	var b bundle
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatal(err)
	}
	if b.Subject.Repo != "https://example.com/org/repo.git" || b.Subject.Commit != f.commit || b.Subject.Dirty {
		t.Errorf("subject = %+v", b.Subject)
	}
}

func TestVerifyRejectsTamperedReport(t *testing.T) {
	f := signed(t)
	data, _ := os.ReadFile(f.bundle)
	tampered := strings.Replace(string(data), "VXA001", "VXA002", 1)
	if tampered == string(data) {
		t.Fatal("tamper did not change the bundle")
	}
	if err := os.WriteFile(f.bundle, []byte(tampered), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := f.verify(t); code != 1 || !strings.Contains(out, "report hash") {
		t.Errorf("verify = %d %q", code, out)
	}
}

func TestVerifyRejectsRehashedReport(t *testing.T) {
	f := signed(t)
	var b bundle
	data, _ := os.ReadFile(f.bundle)
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatal(err)
	}
	b.Report = json.RawMessage(`{"version":1,"findings":[]}`)
	b.ReportSHA256, _ = reportHash(b.Report)
	out, _ := json.Marshal(b)
	if err := os.WriteFile(f.bundle, out, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, msg := f.verify(t); code != 1 || !strings.Contains(msg, "signature") {
		t.Errorf("verify = %d %q", code, msg)
	}
}

func TestVerifyRejectsWrongKey(t *testing.T) {
	f := signed(t)
	other := t.TempDir()
	if code, out := run(t, "keygen", "-out", other); code != 0 {
		t.Fatalf("keygen = %d %s", code, out)
	}
	code, out := run(t, "verify", "-pub", filepath.Join(other, pubFile), f.bundle)
	if code != 1 || !strings.Contains(out, "signature") {
		t.Errorf("verify = %d %q", code, out)
	}
}

func TestVerifyRejectsCommitMismatch(t *testing.T) {
	f := signed(t)
	if code, out := f.verify(t, "-commit", strings.Repeat("0", 40)); code != 1 || !strings.Contains(out, "commit") {
		t.Errorf("verify = %d %q", code, out)
	}
}

func TestSignMarksDirtyTree(t *testing.T) {
	repo, _ := gitRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "x.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	subj, err := gitSubject(repo)
	if err != nil || !subj.Dirty {
		t.Errorf("subject = %+v err=%v, want dirty", subj, err)
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{{}, {"nope"}, {"sign"}, {"verify"}} {
		if code, _ := run(t, args...); code != 2 {
			t.Errorf("Main(%v) = %d, want 2", args, code)
		}
	}
}
