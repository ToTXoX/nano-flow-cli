package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOfflineCommandInfo(t *testing.T) {
	for _, command := range capabilities()["commands"].([]string) {
		for _, flag := range []string{"--help", "-h", "/?"} {
			if commandInfo([]string{command, flag}) == "" {
				t.Errorf("no help for %s %s", command, flag)
			}
		}
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, usage},
		{[]string{"-h"}, usage},
		{[]string{"help", "generate"}, generateUsage},
		{[]string{"generate", " Help "}, generateUsage},
		{[]string{"generate", "boat", "--reference", "missing.png", "-h"}, generateUsage},
		{[]string{"generate", "--prompt", "--help"}, generateUsage},
		{[]string{"generate", "--version"}, "Nano Flow " + version},
		{[]string{"api", "info", "--help"}, apiUsage},
		{[]string{"generate", "a sign saying --help"}, ""},
		{[]string{"generate", "--prompt=--help"}, ""},
	} {
		if got := commandInfo(tc.args); got != tc.want {
			t.Errorf("unexpected info for %q: %q", tc.args, got)
		}
	}
}

func TestGenerateDiscoveryNeverConnects(t *testing.T) {
	// A probe must not even request status. Trap IPC before exercising both
	// the executable entry point and the internal command dispatcher.
	oldArgs, oldConnect := os.Args, connectClient
	t.Cleanup(func() { os.Args, connectClient = oldArgs, oldConnect })
	connectClient = func() (net.Conn, error) {
		t.Fatalf("unexpected browser request for %q", os.Args)
		return nil, os.ErrNotExist
	}
	for _, args := range [][]string{
		{"--help"}, {"-h"}, {"help"}, {"-help"}, {"/?"}, {" --HELP "},
		{"--version"}, {"-V"}, {"Version"}, {"/version"}, {"--help", "--ratio", "1:1"},
		{"boat", "--help"}, {"--prompt", "--help"},
		{"--prompt", "boat", "--ratio", "9:16", "-h"},
		{}, {" "}, {"--json"}, {"--typo"}, {"--typo=x"}, {"--ratio=1:1"}, {"--"},
		{"--prompt"}, {"--prompt", "--unknown"}, {"--prompt="}, {"--prompt", "  "},
		{"boat", "--prompt", "other"}, {"--prompt=a", "--prompt=b"},
		{"--prompt", "boat", "--invalid"}, {"boat", "--ratio", "-h"},
	} {
		os.Args = append([]string{"flow", "generate"}, args...)
		if commandInfo(os.Args[1:]) != "" {
			main()
		}
		if _, err := cli(os.Args[1:]); err == nil || failure("generate", err)["submission"] != "none" {
			t.Fatalf("unsafe argument handling for %q: %v", args, err)
		}
	}
}

func TestGeneratePromptForms(t *testing.T) {
	for _, tc := range []struct {
		args          []string
		prompt, ratio string
	}{
		{[]string{" blue boat "}, "blue boat", ""},
		{[]string{"--prompt", "blue boat", "--ratio", "9:16"}, "blue boat", "9:16"},
		{[]string{"--ratio=1:1", "--prompt=blue boat"}, "blue boat", "1:1"},
		{[]string{"--prompt=--help"}, "--help", ""},
		{[]string{"a sign saying --help"}, "a sign saying --help", ""},
	} {
		q := Request{ID: "test", Method: "generate"}
		if _, err := q.parseGenerate(tc.args); err != nil || q.Prompt != tc.prompt || q.Ratio != tc.ratio {
			t.Fatalf("%q: %+v, %v", tc.args, q, err)
		}
	}
	var q Request
	if _, err := q.parseGenerate([]string{"--prompt", strings.Repeat("图", 10001)}); err == nil {
		t.Fatal("oversized prompt accepted")
	}
}

func TestProtocol(t *testing.T) {
	// Use an isolated listener so tests can never send a prompt to the user's browser.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	done := make(chan error, 1)
	started := make(chan Request, 1)
	finish := make(chan struct{})
	var pic bytes.Buffer
	png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 2, 1)))
	go func() {
		done <- serve(l, func(ctx context.Context, q Request, send func(Reply)) error {
			if q.Method == "prepare" {
				send(Reply{ID: q.ID, Status: json.RawMessage(`{"directMode":true}`)})
				return nil
			}
			started <- q
			<-finish
			for i := 1; i <= 2; i++ {
				send(Reply{ID: q.ID, Index: i, Count: 2, Original: true, Data: pic.Bytes()})
			}
			send(Reply{ID: q.ID, Count: 2, Done: true})
			return nil
		})
	}()
	p, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.SetDeadline(time.Now().Add(3 * time.Second))
	prepare := Request{ID: "prep", Method: "prepare"}
	if err = sendJSON(p, prepare); err != nil {
		t.Fatal(err)
	}
	if status, err := receive(p, prepare, "", nil); err != nil || status["directMode"] != true {
		t.Fatal(status, err)
	}
	dial := func(id string) net.Conn {
		c, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(3 * time.Second))
		if err = sendJSON(c, Request{ID: id, Method: "generate", Prompt: "纸船"}); err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := dial("a")
	defer c.Close()
	if q := <-started; q.Prompt != "纸船" {
		t.Fatal(q)
	}
	second := dial("b")
	defer second.Close()
	busy, err := readFrame(second, 1000)
	var reply Reply
	if err != nil || json.Unmarshal(busy, &reply) != nil || reply.ID != "b" || reply.Error == "" {
		t.Fatal(err, string(busy))
	}
	stop, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer stop.Close()
	if err = disconnectClient(stop); err == nil || failure("uninstall", err)["code"] != "BUSY" {
		t.Fatal("uninstall interrupted an active generation", err)
	}
	close(finish)
	dir := t.TempDir()
	result, err := receive(c, Request{ID: "a", Method: "generate"}, filepath.Join(dir, "图片.png"), nil)
	if err != nil || result["count"] != 2 {
		t.Fatal(result, err)
	}
	for _, name := range []string{"图片.png", "图片-2.png"} {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, pic.Bytes()) {
			t.Fatal(err)
		}
		if saveImage(path, pic.Bytes()) == nil {
			t.Fatal("overwrote existing path")
		}
	}
	l.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
func TestValidation(t *testing.T) {
	if _, err := cli([]string{"generate", " "}); err == nil {
		t.Fatal("empty prompt")
	}
	if _, err := cli([]string{"generate", "test", "-o", "bad.gif"}); err == nil {
		t.Fatal("wrong format")
	}
	if _, _, err := outputImage([]byte("oops"), ""); err == nil {
		t.Fatal("not PNG")
	}
	if _, err := readFrame(bytes.NewReader([]byte{255, 255, 255, 255}), maxFrame); err == nil {
		t.Fatal("oversize")
	}
}
