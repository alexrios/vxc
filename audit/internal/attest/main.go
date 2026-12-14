package attest

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	keyFile = "vxaudit.key"
	pubFile = "vxaudit.pub"
)

// Main runs keygen, sign or verify; args start at the subcommand. It returns 0 on success, 1 on a failed verification and 2 on any other error.
func Main(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: attest keygen|sign|verify [flags]")
		return 2
	}
	var err error
	switch args[0] {
	case "keygen":
		err = keygen(args[1:], stdout)
	case "sign":
		err = sign(args[1:], stdout)
	case "verify":
		err = verify(args[1:], stdout)
	default:
		err = fmt.Errorf("unknown subcommand %q", args[0])
	}
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errMismatch):
		fmt.Fprintf(stdout, "FAIL %v\n", err)
		return 1
	case errors.Is(err, flag.ErrHelp):
		return 0
	}
	fmt.Fprintf(stderr, "vxaudit attest: %v\n", err)
	return 2
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func keygen(args []string, stdout io.Writer) error {
	fs := newFlags("keygen")
	out := fs.String("out", ".", "directory for vxaudit.key and vxaudit.pub")
	if err := fs.Parse(args); err != nil {
		return err
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generate key: %w", err)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", *out, err)
	}
	if err := writeKey(filepath.Join(*out, keyFile), priv, 0o600); err != nil {
		return err
	}
	if err := writeKey(filepath.Join(*out, pubFile), pub, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "wrote %s and %s\n", keyFile, pubFile)
	return nil
}

func writeKey(path string, key []byte, mode os.FileMode) error {
	data := base64.StdEncoding.EncodeToString(key) + "\n"
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return os.Chmod(path, mode)
}

func readKey(path string, size int) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read key: %w", err)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(key) != size {
		return nil, fmt.Errorf("%s is not a vxaudit key", path)
	}
	return key, nil
}

func sign(args []string, stdout io.Writer) error {
	fs := newFlags("sign")
	keyPath := fs.String("key", keyFile, "private key file")
	reportPath := fs.String("report", "", "JSON report to sign")
	out := fs.String("out", "", "bundle file to write")
	repo := fs.String("repo", ".", "git checkout the report describes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *reportPath == "" || *out == "" {
		return errors.New("sign needs -report and -out")
	}
	key, err := readKey(*keyPath, ed25519.PrivateKeySize)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(*reportPath)
	if err != nil {
		return fmt.Errorf("read report: %w", err)
	}
	subj, err := gitSubject(*repo)
	if err != nil {
		return err
	}
	b, err := newBundle(ed25519.PrivateKey(key), data, subj, time.Now())
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return fmt.Errorf("encode bundle: %w", err)
	}
	if err := os.WriteFile(*out, append(encoded, '\n'), 0o644); err != nil {
		return fmt.Errorf("write bundle: %w", err)
	}
	fmt.Fprintf(stdout, "signed %s at %s\n", *out, subj.Commit)
	return nil
}

func verify(args []string, stdout io.Writer) error {
	fs := newFlags("verify")
	pubPath := fs.String("pub", pubFile, "public key file")
	commit := fs.String("commit", "", "commit the bundle must describe")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return errors.New("verify needs a bundle file")
	}
	if err := fs.Parse(rest[1:]); err != nil {
		return err
	}
	pub, err := readKey(*pubPath, ed25519.PublicKeySize)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(rest[0])
	if err != nil {
		return fmt.Errorf("read bundle: %w", err)
	}
	var b bundle
	if err := json.Unmarshal(data, &b); err != nil {
		return fmt.Errorf("decode bundle: %w", err)
	}
	if err := check(&b, ed25519.PublicKey(pub), *commit); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "OK %s at %s\n", b.Subject.Repo, b.Subject.Commit)
	return nil
}
