package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type reply struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

func drive(t *testing.T, lines ...string) []reply {
	t.Helper()
	old := stdin
	stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	defer func() { stdin = old }()
	var out, errBuf bytes.Buffer
	if code := Main(nil, &out, &errBuf); code != 0 {
		t.Fatalf("Main = %d, stderr %q", code, errBuf.String())
	}
	var replies []reply
	sc := bufio.NewScanner(&out)
	for sc.Scan() {
		var r reply
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("bad response line %q: %v", sc.Text(), err)
		}
		replies = append(replies, r)
	}
	return replies
}

func call(id int, name, args string) string {
	return `{"jsonrpc":"2.0","id":` + string(rune('0'+id)) + `,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}

func toolText(t *testing.T, r reply) (string, bool) {
	t.Helper()
	var res toolResult
	if err := json.Unmarshal(r.Result, &res); err != nil || len(res.Content) != 1 {
		t.Fatalf("bad tool result %s: %v", r.Result, err)
	}
	return res.Content[0].Text, res.IsError
}

func TestInitializeNegotiatesAndSkipsNotifications(t *testing.T) {
	got := drive(t,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":"x","method":"initialize","params":{"protocolVersion":"1999-01-01"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`,
	)
	if len(got) != 3 {
		t.Fatalf("got %d replies, want 3 (notification gets none)", len(got))
	}
	var init struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Capabilities    map[string]any `json:"capabilities"`
		ServerInfo      struct{ Name string }
	}
	if err := json.Unmarshal(got[0].Result, &init); err != nil {
		t.Fatal(err)
	}
	if init.ProtocolVersion != "2024-11-05" || init.ServerInfo.Name != "vxaudit" || init.Capabilities["tools"] == nil {
		t.Errorf("initialize = %+v", init)
	}
	if string(got[1].ID) != `"x"` || !strings.Contains(string(got[1].Result), latestProtocol) {
		t.Errorf("fallback reply = %s %s", got[1].ID, got[1].Result)
	}
	if string(got[2].ID) != "3" || string(got[2].Result) != "{}" {
		t.Errorf("ping = %s %s", got[2].ID, got[2].Result)
	}
}

func TestErrorCodes(t *testing.T) {
	got := drive(t,
		`{"jsonrpc":"2.0","id":1,"method":"nope"}`,
		`not json`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"ghost"}}`,
		`{"jsonrpc":"1.0","id":4,"method":"ping"}`,
	)
	want := []int{codeMethod, codeParse, codeParams, codeInvalidRequest}
	if len(got) != len(want) {
		t.Fatalf("got %d replies", len(got))
	}
	for i, w := range want {
		if got[i].Error == nil || got[i].Error.Code != w {
			t.Errorf("reply %d error = %+v, want code %d", i, got[i].Error, w)
		}
	}
	if string(got[1].ID) != "null" || string(got[0].ID) != "1" || string(got[3].ID) != "4" {
		t.Errorf("ids = %s %s %s", got[0].ID, got[1].ID, got[3].ID)
	}
}

func TestToolsList(t *testing.T) {
	got := drive(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	var res struct {
		Tools []struct {
			Name        string
			InputSchema map[string]any
		}
	}
	if err := json.Unmarshal(got[0].Result, &res); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
		if tl.InputSchema["type"] != "object" {
			t.Errorf("%s schema type = %v", tl.Name, tl.InputSchema["type"])
		}
	}
	if strings.Join(names, ",") != "analyze,report,explain,next_task,kill" {
		t.Errorf("tools = %v", names)
	}
}

func TestExplain(t *testing.T) {
	got := drive(t, call(1, "explain", `{"rule":"vxa900"}`), call(2, "explain", `{"rule":"VXA999"}`))
	body, isErr := toolText(t, got[0])
	if isErr || !strings.HasPrefix(body, "VXA900 expired-waiver") {
		t.Errorf("explain = %q err=%v", body, isErr)
	}
	if _, isErr := toolText(t, got[1]); !isErr {
		t.Error("unknown rule must set isError")
	}
}

func TestExplainOrderDependentTest(t *testing.T) {
	got := drive(t, call(1, "explain", `{"rule":"VXA009"}`))
	body, isErr := toolText(t, got[0])
	if isErr || !strings.HasPrefix(body, "VXA009 order-dependent-test") || !strings.Contains(body, "t.Cleanup") || !strings.Contains(body, "TestMain") {
		t.Errorf("explain = %q err=%v", body, isErr)
	}
}

func TestReportAndNextTask(t *testing.T) {
	path, err := filepath.Abs("testdata/report.json")
	if err != nil {
		t.Fatal(err)
	}
	got := drive(t,
		call(1, "report", `{"path":"`+path+`"}`),
		call(2, "report", `{"path":"`+path+`","format":"md"}`),
		call(3, "next_task", `{"path":"`+path+`"}`),
		call(4, "next_task", `{"path":"`+path+`","skip":1}`),
		call(5, "next_task", `{"path":"`+path+`","skip":9}`),
		call(6, "report", `{"path":"`+path+`.missing"}`),
	)
	if body, _ := toolText(t, got[0]); !strings.HasPrefix(body, "# vxaudit ai v1") || !strings.Contains(body, "fn=Parse") {
		t.Errorf("ai = %q", body)
	}
	if body, _ := toolText(t, got[1]); !strings.Contains(body, "#") {
		t.Errorf("md = %q", body)
	}
	first, _ := toolText(t, got[2])
	if !strings.Contains(first, `"kind":"redundant-test"`) {
		t.Errorf("first task = %q", first)
	}
	second, _ := toolText(t, got[3])
	if !strings.Contains(second, `"kind":"pseudo-tested"`) {
		t.Errorf("second task = %q", second)
	}
	if body, _ := toolText(t, got[4]); body != "no task left" {
		t.Errorf("past end = %q", body)
	}
	if _, isErr := toolText(t, got[5]); !isErr {
		t.Error("missing report must set isError")
	}
}

func fakeBinary(t *testing.T, script string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "fake")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	old := executable
	executable = func() (string, error) { return p, nil }
	t.Cleanup(func() { executable = old })
}

func TestAnalyzeExitCodes(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	fakeBinary(t, `echo "args: $*"; [ "$1" = "-format" ] && [ "$2" = ai ] && exit ${FAKE_EXIT:-1}`)
	got := drive(t, call(1, "analyze", `{"patterns":["./x"],"mutate":true,"oracle":3,"dir":"`+t.TempDir()+`"}`))
	body, isErr := toolText(t, got[0])
	if isErr || body != "args: -format ai -mutate -oracle 3 ./x\n" {
		t.Errorf("exit 1 = %q err=%v", body, isErr)
	}
	t.Setenv("FAKE_EXIT", "2")
	got = drive(t, call(1, "analyze", `{}`))
	if _, isErr := toolText(t, got[0]); !isErr {
		t.Error("exit 2 must set isError")
	}
}
