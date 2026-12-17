package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Conn handles Content-Length framed JSON-RPC 2.0 messages over an io.Reader and io.Writer.
type Conn struct {
	reader  *bufio.Reader
	writer  io.Writer
	writeMu sync.Mutex
	nextID  atomic.Int64
}

// NewConn creates a Conn wrapping r and w.
func NewConn(r io.Reader, w io.Writer) *Conn {
	return &Conn{
		reader: bufio.NewReader(r),
		writer: w,
	}
}

// ReadMessage reads a single Content-Length framed JSON-RPC message.
func (c *Conn) ReadMessage() (*RPCMessage, error) {
	contentLength := -1

	for {
		line, err := c.reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "" {
			break
		}
		colonIdx := strings.IndexByte(trimmed, ':')
		if colonIdx < 0 {
			continue
		}
		key := strings.TrimSpace(trimmed[:colonIdx])
		val := strings.TrimSpace(trimmed[colonIdx+1:])
		if strings.EqualFold(key, "Content-Length") {
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("invalid Content-Length %q", val)
			}
			contentLength = n
		}
	}

	if contentLength < 0 {
		return nil, fmt.Errorf("missing Content-Length header")
	}

	payload := make([]byte, contentLength)
	if _, err := io.ReadFull(c.reader, payload); err != nil {
		return nil, fmt.Errorf("read payload: %w", err)
	}

	var msg RPCMessage
	if err := json.Unmarshal(payload, &msg); err != nil {
		return nil, fmt.Errorf("unmarshal RPCMessage: %w", err)
	}
	return &msg, nil
}

// SendResponse sends a JSON-RPC 2.0 response with the given ID and result.
func (c *Conn) SendResponse(id *json.RawMessage, result any) error {
	msg := RPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}
	return c.writeJSON(msg)
}

// SendError sends a JSON-RPC 2.0 error response with the given ID and error.
func (c *Conn) SendError(id *json.RawMessage, rpcErr *RPCError) error {
	msg := RPCErrorResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   rpcErr,
	}
	return c.writeJSON(msg)
}

// SendNotification sends a JSON-RPC 2.0 notification (no ID).
func (c *Conn) SendNotification(method string, params any) error {
	rawParams, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("marshal notification params: %w", err)
	}
	msg := RPCMessage{
		JSONRPC: "2.0",
		Method:  method,
		Params:  rawParams,
	}
	return c.writeJSON(msg)
}

// SendRequest sends a JSON-RPC 2.0 server-to-client request with a unique numeric ID.
func (c *Conn) SendRequest(method string, params any) error {
	rawParams, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("marshal request params: %w", err)
	}
	id := json.RawMessage(strconv.FormatInt(c.nextID.Add(1), 10))
	msg := RPCMessage{
		JSONRPC: "2.0",
		ID:      &id,
		Method:  method,
		Params:  rawParams,
	}
	return c.writeJSON(msg)
}

func (c *Conn) writeMessage(msg RPCMessage) error {
	return c.writeJSON(msg)
}

func (c *Conn) writeJSON(v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshal JSON-RPC message: %w", err)
	}

	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(payload))

	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if _, err := io.WriteString(c.writer, header); err != nil {
		return err
	}
	if _, err := c.writer.Write(payload); err != nil {
		return err
	}
	return nil
}
