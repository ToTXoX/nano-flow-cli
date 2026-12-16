package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"time"
)

const (
	busyMessage = "当前有任务执行中，请等待完成。"
	hostName    = "com.googleflow.bridge"
	origin      = "chrome-extension://degbcenhifiaeahepnnmpgcnlpagepef/"
	deadline    = 210 * time.Second
	maxFrame    = 30 << 20
)

type Request struct {
	Browser          string      `json:"browser,omitempty"`
	ExpectedProject  string      `json:"expectedProject,omitempty"`
	outputMime       string      // Local encoder preference, never sent to the browser.
	ID               string      `json:"id"`
	Method           string      `json:"method"`
	Prompt           string      `json:"prompt,omitempty"`
	Ratio            string      `json:"aspectRatio,omitempty"`
	References       []reference `json:"references,omitempty"`
	ExpectedSettings string      `json:"expectedSettings,omitempty"`
}
type Reply struct {
	Code     string          `json:"code,omitempty"`
	Action   string          `json:"action,omitempty"`
	Original bool            `json:"original,omitempty"`
	ID       string          `json:"id,omitempty"`
	Status   json.RawMessage `json:"status,omitempty"`
	Error    string          `json:"error,omitempty"`
	Data     []byte          `json:"data,omitempty"`
	Count    int             `json:"count,omitempty"`
	Index    int             `json:"index,omitempty"`
	Done     bool            `json:"done,omitempty"`
}

// Local clients use a native-endian length followed by UTF-8 JSON.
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

type handler func(context.Context, Request, func(Reply)) error

func serve(listener net.Listener, handle handler) error {
	var busy atomic.Bool
	for {
		conn, err := listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return nil
		}
		if err != nil {
			return err
		}
		go func() {
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(4 * time.Second))
			data, err := readFrame(conn, maxRequestBytes)
			var q Request
			if err != nil || json.Unmarshal(data, &q) != nil || q.ID == "" || len(q.ID) > 128 {
				return
			}
			timeout := deadline
			switch q.Method {
			case "start":
				timeout = startTimeout
			case "prepare":
				timeout = 30 * time.Second
			case "status":
				timeout = 12 * time.Second
			case "generate", "generateWithOptions", "disconnect":
			default:
				return
			}
			if !busy.CompareAndSwap(false, true) {
				sendJSON(conn, Reply{ID: q.ID, Error: busyMessage})
				return
			}
			if q.Method == "disconnect" {
				if handle != nil {
					if err := handle(context.Background(), q, nil); err != nil {
						busy.Store(false)
						sendJSON(conn, Reply{ID: q.ID, Error: err.Error()})
						return
					}
				}
				sendJSON(conn, Reply{ID: q.ID, Done: true})
				listener.Close()
				return
			}

			conn.SetDeadline(time.Now().Add(timeout))
			ctx, cancel := context.WithTimeout(context.Background(), timeout-2*time.Second)
			defer cancel()
			// Hold the slot until the job finishes, even if the caller disconnects.
			var final Reply
			send := func(reply Reply) {
				if reply.Done || reply.Status != nil {
					final = reply
					return
				}
				_ = sendJSON(conn, reply)
			}
			if err = handle(ctx, q, send); err != nil {
				final = Reply{ID: q.ID, Error: err.Error()}
				var ce *commandError
				if errors.As(err, &ce) {
					final.Code, final.Action = ce.code, ce.action
				}
			}
			busy.Store(false)
			if final.ID == q.ID {
				_ = sendJSON(conn, final)
			}
		}()
	}
}
