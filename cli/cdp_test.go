package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gorilla/websocket"
)

// Only used by the offline web console test against a disposable fixture.
// Calls are serialized by the IPC server. Drain unsolicited events while idle.
type browserConn struct {
	socket  *websocket.Conn
	replies chan []byte
	stopped chan struct{}
	seq     int
}

var errDisconnected = errors.New("浏览器连接中断，请检查项目后重新连接。")

func openCDP(ctx context.Context, endpoint string) (*browserConn, error) {
	// No environment proxy, credentials, redirects or fallback port discovery.
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	socket, response, err := dialer.DialContext(ctx, endpoint, nil)
	if response != nil {
		response.Body.Close()
	}
	if err != nil {
		return nil, err
	}
	socket.SetReadLimit(maxFrame + (1 << 20))
	b := &browserConn{socket: socket, replies: make(chan []byte, 1), stopped: make(chan struct{})}
	go b.drain()
	return b, nil
}

func (b *browserConn) drain() {
	defer close(b.replies)
	for {
		kind, data, err := b.socket.ReadMessage()
		if err != nil || kind != websocket.TextMessage {
			return
		}
		var header struct{ ID int }
		if json.Unmarshal(data, &header) != nil {
			return
		}
		if header.ID == 0 {
			continue
		}
		select {
		case b.replies <- data:
		case <-b.stopped:
			return
		}
	}
}

func (b *browserConn) call(ctx context.Context, session, method string, p params, result any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.seq++
	msg := params{"id": b.seq, "method": method}
	if p != nil {
		msg["params"] = p
	}
	if session != "" {
		msg["sessionId"] = session
	}
	deadline, _ := ctx.Deadline()
	b.socket.SetWriteDeadline(deadline)
	if err := b.socket.WriteJSON(msg); err != nil {
		return errDisconnected
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case data, ok := <-b.replies:
			if !ok {
				return errDisconnected
			}
			var reply struct {
				ID     int
				Result json.RawMessage
				Error  *struct{ Code int }
			}
			if json.Unmarshal(data, &reply) != nil {
				return errDisconnected
			}
			if reply.ID != b.seq {
				continue
			}
			if reply.Error != nil {
				return fmt.Errorf("浏览器命令 %s 失败 (%d)，请检查页面是否已刷新", method, reply.Error.Code)
			}
			if result == nil {
				return nil
			}
			return json.Unmarshal(reply.Result, result)
		}
	}
}

func (b *browserConn) close() {
	if b == nil {
		return
	}
	close(b.stopped)
	_ = b.socket.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(250*time.Millisecond))
	b.socket.Close()
}

type browserTab struct {
	ID        string `json:"targetId"`
	Type, URL string
}

func (b *browserConn) tabs(ctx context.Context) ([]browserTab, error) {
	var list struct{ TargetInfos []browserTab }
	if err := b.call(ctx, "", "Target.getTargets", params{"filter": []params{{"type": "page"}}}, &list); err != nil {
		return nil, err
	}
	var pages []browserTab
	for _, tab := range list.TargetInfos {
		if tab.Type == "page" {
			pages = append(pages, tab)
		}
	}
	return pages, nil
}

type pageSession struct {
	*browserConn
	id    string
	world int
}

func (b *browserConn) attach(ctx context.Context, tab browserTab) (*pageSession, error) {
	var session struct{ SessionID string }
	if err := b.call(ctx, "", "Target.attachToTarget", params{"targetId": tab.ID, "flatten": true}, &session); err != nil {
		return nil, err
	}
	if session.SessionID == "" {
		return nil, errDisconnected
	}
	return &pageSession{browserConn: b, id: session.SessionID}, nil
}

func (s *pageSession) detach() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = s.call(ctx, "", "Target.detachFromTarget", params{"sessionId": s.id}, nil)
}

func (s *pageSession) eval(ctx context.Context, world int, expr string, out any) error {
	p := params{"expression": expr, "returnByValue": true, "awaitPromise": true}
	if world != 0 {
		p["contextId"] = world
	}
	var response struct {
		Result           struct{ Value json.RawMessage }
		ExceptionDetails json.RawMessage
	}
	if err := s.call(ctx, s.id, "Runtime.evaluate", p, &response); err != nil {
		return err
	}
	if len(response.ExceptionDetails) > 0 {
		return errors.New("Flow 页面脚本执行失败，请检查项目或刷新 Flow 项目页。")
	}
	if out == nil {
		return nil
	}
	if len(response.Result.Value) == 0 || bytes.Equal(response.Result.Value, []byte("null")) {
		return errors.New("未收到页面结果")
	}
	return json.Unmarshal(response.Result.Value, out)
}
