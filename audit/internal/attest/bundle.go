// Package attest signs a vxaudit report into an evidence bundle and verifies it later.
package attest

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"
	"time"
)

const bundleVersion = 1

type subject struct {
	Repo   string `json:"repo"`
	Commit string `json:"commit"`
	Dirty  bool   `json:"dirty"`
}

type toolInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Go      string `json:"go"`
}

type payload struct {
	Version      int             `json:"version"`
	Subject      subject         `json:"subject"`
	ReportSHA256 string          `json:"report_sha256"`
	Report       json.RawMessage `json:"report"`
	Tool         toolInfo        `json:"tool"`
	Created      string          `json:"created"`
}

type bundle struct {
	payload
	Signature string `json:"signature"`
}

func (b bundle) MarshalJSON() ([]byte, error) {
	body, err := json.Marshal(b.payload)
	if err != nil {
		return nil, err
	}
	sig, err := json.Marshal(b.Signature)
	if err != nil {
		return nil, err
	}
	return append(append(body[:len(body)-1], `,"signature":`...), append(sig, '}')...), nil
}

func (b *bundle) UnmarshalJSON(data []byte) error {
	var raw struct {
		payload
		Signature string `json:"signature"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	b.payload, b.Signature = raw.payload, raw.Signature
	return nil
}

func compactReport(data []byte) (json.RawMessage, error) {
	var buf bytes.Buffer
	if err := json.Compact(&buf, data); err != nil {
		return nil, fmt.Errorf("report is not valid JSON: %w", err)
	}
	return json.Marshal(json.RawMessage(buf.Bytes()))
}

func reportHash(report json.RawMessage) (string, error) {
	compact, err := compactReport(report)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(compact)
	return hex.EncodeToString(sum[:]), nil
}

func canonical(p payload) ([]byte, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("canonical payload: %w", err)
	}
	return data, nil
}

func buildTool() toolInfo {
	version := "devel"
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		version = bi.Main.Version
	}
	return toolInfo{Name: "vxaudit", Version: version, Go: runtime.Version()}
}

func newBundle(key ed25519.PrivateKey, reportData []byte, subj subject, now time.Time) (*bundle, error) {
	report, err := compactReport(reportData)
	if err != nil {
		return nil, err
	}
	hash, err := reportHash(report)
	if err != nil {
		return nil, err
	}
	p := payload{
		Version: bundleVersion, Subject: subj, ReportSHA256: hash, Report: report,
		Tool: buildTool(), Created: now.UTC().Format(time.RFC3339),
	}
	msg, err := canonical(p)
	if err != nil {
		return nil, err
	}
	return &bundle{payload: p, Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, msg))}, nil
}

var errMismatch = errors.New("mismatch")

func mismatch(format string, a ...any) error {
	return fmt.Errorf("%w: %s", errMismatch, fmt.Sprintf(format, a...))
}

func check(b *bundle, pub ed25519.PublicKey, commit string) error {
	hash, err := reportHash(b.Report)
	if err != nil {
		return mismatch("%v", err)
	}
	if hash != b.ReportSHA256 {
		return mismatch("report hash differs from report_sha256")
	}
	sig, err := base64.StdEncoding.DecodeString(b.Signature)
	if err != nil {
		return mismatch("signature is not base64")
	}
	msg, err := canonical(b.payload)
	if err != nil {
		return err
	}
	if !ed25519.Verify(pub, msg, sig) {
		return mismatch("signature does not match the key")
	}
	if commit != "" && b.Subject.Commit != commit {
		return mismatch("bundle commit %s, wanted %s", b.Subject.Commit, commit)
	}
	return nil
}
