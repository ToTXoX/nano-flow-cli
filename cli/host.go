package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"
	"unicode/utf8"
)

const (
	busyMessage = "当前有任务执行中，请等待完成。"
	hostName    = "com.googleflow.bridge"
	origin      = "chrome-extension://degbcenhifiaeahepnnmpgcnlpagepef/"
	deadline    = 210 * time.Second
	maxFrame    = 30 << 20
)

type Request struct {
	outputMime       string      // Local encoder preference, never sent to the browser.
	ID               string      `json:"id"`
	Method           string      `json:"method"`
	Prompt           string      `json:"prompt,omitempty"`
	Ratio            string      `json:"aspectRatio,omitempty"`
	References       []reference `json:"references,omitempty"`
	ExpectedSettings string      `json:"expectedSettings,omitempty"`
}
type Reply struct {
	Original bool            `json:"original,omitempty"`
	ID       string          `json:"id,omitempty"`
	Status   json.RawMessage `json:"status,omitempty"`
	Error    string          `json:"error,omitempty"`
	Data     []byte          `json:"data,omitempty"`
	Count    int             `json:"count,omitempty"`
	Index    int             `json:"index,omitempty"`
	Done     bool            `json:"done,omitempty"`
}

// Both the browser and local clients use a native-endian length followed by UTF-8 JSON.
func readFrame(r io.Reader, limit uint32) ([]byte, error) {
	var n uint32
	if err := binary.Read(r, binary.NativeEndian, &n); err != nil {
		return nil, err
	}
	if n == 0 || n > limit {
		return nil, fmt.Errorf("消息大小无效 (%d)", n)
	}
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return b, err
}

func writeFrame(w io.Writer, b []byte) error {
	if err := binary.Write(w, binary.NativeEndian, uint32(len(b))); err != nil {
		return err
	}
	_, err := w.Write(b)
	return err
}

func sendJSON(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeFrame(w, b)
}

// Native Messaging limits each host-to-browser message to 1 MiB.
// Split the encoded JSON on UTF-8 boundaries with room for string escaping.
func sendRequest(out io.Writer, req Request) error {
	raw, err := json.Marshal(req)
	if err != nil {
		return err
	}
	const chunk = 384 << 10
	if len(raw) <= chunk {
		return writeFrame(out, raw)
	}
	for index := 0; len(raw) > 0; index++ {
		n := min(len(raw), chunk)
		for n < len(raw) && !utf8.RuneStart(raw[n]) {
			n--
		}
		if err = sendJSON(out, map[string]any{"id": req.ID, "method": "requestChunk", "index": index, "data": string(raw[:n]), "last": n == len(raw)}); err != nil {
			return err
		}
		raw = raw[n:]
	}
	return nil
}

// The host never receives a filesystem path. Only the caller can choose where to save.
func host() error {
	listener, err := listenIPC()
	if err != nil {
		return err
	}
	defer listener.Close()
	return serve(listener, os.Stdin, os.Stdout)
}

func serve(listener net.Listener, in io.Reader, out io.Writer) error {
	stop := make(chan struct{})
	defer close(stop)
	clients := make(chan net.Conn)
	failures := make(chan error, 2)
	messages := make(chan []byte)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				failures <- err
				return
			}
			select {
			case clients <- conn:
			case <-stop:
				conn.Close()
				return
			}
		}
	}()
	go func() {
		for {
			b, err := readFrame(in, maxFrame)
			if err != nil {
				failures <- err
				return
			}
			select {
			case messages <- b:
			case <-stop:
				return
			}
		}
	}()
	if err := sendJSON(out, map[string]bool{"ready": true}); err != nil {
		return err
	}
	var pending net.Conn
	var id string
	var timeout <-chan time.Time
	defer func() {
		if pending != nil {
			pending.Close()
		}
	}()
	for {
		select {
		case err := <-failures:
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		case <-timeout:
			return errors.New("浏览器请求超时，请检查项目后重新连接")
		case c := <-clients:
			c.SetDeadline(time.Now().Add(3 * time.Second))
			raw, err := readFrame(c, maxRequestBytes)
			var req Request
			if err != nil || json.Unmarshal(raw, &req) != nil || req.ID == "" || len(req.ID) > 128 ||
				(req.Method != "status" && req.Method != "prepare" && req.Method != "generate" && req.Method != "generateWithOptions" && req.Method != "disconnect") {
				c.Close()
				continue
			}
			if pending != nil {
				sendJSON(c, Reply{ID: req.ID, Error: busyMessage})
				c.Close()
				continue
			}
			// Check and disconnect in the same loop that serializes generation.
			if req.Method == "disconnect" {
				sendJSON(c, Reply{ID: req.ID, Done: true})
				c.Close()
				return nil
			}
			id, pending = req.ID, c
			d := deadline
			if req.Method == "status" {
				d = 10 * time.Second
			} else if req.Method == "prepare" {
				d = 30 * time.Second
			}
			c.SetDeadline(time.Now().Add(d))
			timeout = time.After(d)
			if err := sendRequest(out, req); err != nil {
				return err
			}
		case raw := <-messages:
			var meta struct {
				ID, Error string
				Done      bool
				Status    json.RawMessage
			}
			if pending == nil || json.Unmarshal(raw, &meta) != nil || meta.ID != id {
				continue
			}
			// Keep the slot occupied until the browser finishes, even if the CLI exits.
			writeFrame(pending, raw)
			if meta.Error != "" || meta.Done || meta.Status != nil {
				pending.Close()
				pending = nil
				timeout = nil
			}
		}
	}
}
