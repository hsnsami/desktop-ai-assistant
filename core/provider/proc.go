package provider

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"aiasor/core/protocol"
)

type (
	M    = protocol.M
	Obj  = protocol.Obj
	KV   = protocol.KV
	Fail = protocol.Fail
)

var newFail = protocol.NewFail

// errorRing: stderr'in son 40 satırı.
type errorRing struct {
	mu    sync.Mutex
	lines []string
	part  []byte
}

func (r *errorRing) add(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, line)
	if len(r.lines) > 40 {
		r.lines = r.lines[len(r.lines)-40:]
	}
}

func (r *errorRing) Write(p []byte) (int, error) {
	r.mu.Lock()
	r.part = append(r.part, p...)
	var complete []string
	for {
		i := bytes.IndexByte(r.part, '\n')
		if i < 0 {
			break
		}
		complete = append(complete, string(r.part[:i]))
		r.part = r.part[i+1:]
	}
	r.mu.Unlock()
	for _, line := range complete {
		text := strings.ToValidUTF8(line, "�")
		r.add(protocol.Truncate(strings.TrimRightFunc(text, isSpace), 500))
	}
	return len(p), nil
}

func (r *errorRing) text() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.lines, "\n")
}

// Child: satır tabanlı JSON konuşan bir alt süreç; okuma ayrı goroutine'de.
type Child struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	onMessage func(M)
	onExit    func()
	errors    *errorRing
	writeLock sync.Mutex
	exited    atomic.Bool
	job       uintptr // Windows: süreç ağacını birlikte kapatmak için (yoksa 0)
	jobOnce   sync.Once
}

func StartChild(args []string, env []string, dir string, onMessage func(M), onExit func()) (*Child, error) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = env
	child := &Child{cmd: cmd, onMessage: onMessage, onExit: onExit, errors: &errorRing{}}
	cmd.Stderr = child.errors
	cmd.WaitDelay = 2 * time.Second
	Prepare(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	child.stdin = stdin
	child.job = adopt(cmd.Process.Pid)
	go child.read(stdout)
	return child, nil
}

func (c *Child) Alive() bool { return !c.exited.Load() }

func (c *Child) StderrText() string { return c.errors.text() }

func (c *Child) Write(message any) error {
	data, err := protocol.Marshal(message)
	if err != nil {
		return err
	}
	c.writeLock.Lock()
	defer c.writeLock.Unlock()
	if _, err := c.stdin.Write(append(data, '\n')); err != nil {
		return newFail("Sağlayıcının bağlantısı kapandı. Tekrar dene.")
	}
	return nil
}

func (c *Child) read(stdout io.Reader) {
	reader := bufio.NewReaderSize(stdout, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 && utf8.Valid(line) {
			if message, ok := protocol.Decode(line); ok {
				func() {
					defer func() { // okuma döngüsü asla düşmemeli
						if r := recover(); r != nil {
							c.errors.add(fmt.Sprintf("handler: %v", r))
						}
					}()
					c.onMessage(message)
				}()
			}
		}
		if err != nil {
			break
		}
	}
	_ = c.cmd.Wait()
	c.exited.Store(true)
	c.releaseJob()
	if c.onExit != nil {
		c.onExit()
	}
}

// releaseJob: Windows'ta aracın geride bıraktığı alt süreçleri de kapatır.
func (c *Child) releaseJob() { c.jobOnce.Do(func() { release(c.job) }) }

// Stop: terminate, 2 sn bekle, sonra kill.
func (c *Child) Stop() {
	if !c.Alive() || c.cmd.Process == nil {
		return
	}
	terminate(c.cmd.Process)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !c.Alive() {
			c.releaseJob()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = c.cmd.Process.Kill()
	c.releaseJob()
}

// RpcError: sağlayıcının JSON-RPC hata nesnesi.
type RpcError struct{ Err any }

func (e *RpcError) Error() string { return protocol.MustMarshal(e.Err) }

// Rpc: JSON-RPC (Codex app-server ve ACP) istemcisi.
type Rpc struct {
	jsonrpc   bool
	onNotify  func(M)
	onRequest func(M) (any, error)
	mu        sync.Mutex
	pending   map[int64]func(M)
	number    int64
	Child     *Child
}

func StartRpc(args, env []string, dir string, jsonrpc bool, onNotify func(M), onRequest func(M) (any, error)) (*Rpc, error) {
	rpc := &Rpc{jsonrpc: jsonrpc, onNotify: onNotify, onRequest: onRequest, pending: map[int64]func(M){}}
	child, err := StartChild(args, env, dir, rpc.message, rpc.closed)
	if err != nil {
		return nil, err
	}
	rpc.Child = child
	return rpc, nil
}

func (r *Rpc) Alive() bool { return r.Child.Alive() }

func (r *Rpc) header(o Obj) Obj {
	if r.jsonrpc {
		return append(Obj{{"jsonrpc", "2.0"}}, o...)
	}
	return o
}

func idKey(v any) (int64, bool) {
	number, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	key, err := strconv.ParseInt(number.String(), 10, 64)
	return key, err == nil
}

func (r *Rpc) message(message M) {
	_, hasMethod := message["method"]
	id, hasID := message["id"]
	_, hasResult := message["result"]
	_, hasError := message["error"]
	switch {
	case hasMethod && hasID:
		result, err := r.onRequest(message)
		var reply Obj
		if err != nil {
			reply = r.header(Obj{{"id", id}, {"error", Obj{{"code", -32601}, {"message", "Unavailable"}}}})
		} else {
			reply = r.header(Obj{{"id", id}, {"result", result}})
		}
		if err := r.Child.Write(reply); err != nil {
			r.Child.errors.add(fmt.Sprintf("handler: %v", err))
		}
	case hasID && (hasResult || hasError):
		key, ok := idKey(id)
		if !ok {
			return
		}
		r.mu.Lock()
		callback := r.pending[key]
		delete(r.pending, key)
		r.mu.Unlock()
		if callback != nil {
			callback(message)
		}
	case hasMethod:
		r.onNotify(message)
	}
}

func (r *Rpc) closed() {
	r.mu.Lock()
	callbacks := make([]func(M), 0, len(r.pending))
	for _, callback := range r.pending {
		callbacks = append(callbacks, callback)
	}
	r.pending = map[int64]func(M){}
	r.mu.Unlock()
	for _, callback := range callbacks {
		callback(M{"error": M{"message": "closed"}})
	}
}

// StartCall: yanıtı beklemeden istek gönderir; yanıt callback'e gelir.
func (r *Rpc) StartCall(method string, params any, callback func(M)) error {
	r.mu.Lock()
	r.number++
	id := r.number
	r.pending[id] = callback
	r.mu.Unlock()
	return r.Child.Write(r.header(Obj{{"id", id}, {"method", method}, {"params", params}}))
}

// Call: yanıtı bekler (zaman aşımı saniye).
func (r *Rpc) Call(method string, params any, timeout float64) (M, error) {
	box := make(chan M, 1)
	if err := r.StartCall(method, params, func(m M) {
		select {
		case box <- m:
		default:
		}
	}); err != nil {
		return nil, err
	}
	select {
	case message := <-box:
		if errValue, ok := message["error"]; ok {
			return nil, &RpcError{errValue}
		}
		result, _ := message["result"].(map[string]any)
		if result == nil {
			result = M{}
		}
		return result, nil
	case <-time.After(time.Duration(timeout * float64(time.Second))):
		return nil, newFail("Sağlayıcı zamanında cevap vermedi. Tekrar dene.")
	}
}

func (r *Rpc) Notify(method string, params any) error {
	message := r.header(Obj{{"method", method}})
	if params != nil {
		message = append(message, KV{"params", params})
	}
	return r.Child.Write(message)
}

func (r *Rpc) Stop() { r.Child.Stop() }
