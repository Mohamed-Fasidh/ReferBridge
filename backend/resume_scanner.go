package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"time"
)

var errResumeRejected = errors.New("resume rejected by scanner")
var errResumeScanUnavailable = errors.New("resume scanning unavailable")

// scanResumeClamAV uses the ClamAV INSTREAM protocol. The scanner connection
// must be a private, trusted service; the protocol itself does not use TLS.
// Errors fail closed. The caller must not store or expose unscanned content.
func scanResumeClamAV(ctx context.Context, address string, content []byte) error {
	if len(content) == 0 || len(content) > maxResumeBytes {
		return errResumeRejected
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return errResumeScanUnavailable
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		return errResumeScanUnavailable
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if _, err = io.WriteString(conn, "zINSTREAM\x00"); err != nil {
		return errResumeScanUnavailable
	}
	for len(content) > 0 {
		size := len(content)
		if size > 32*1024 {
			size = 32 * 1024
		}
		var header [4]byte
		binary.BigEndian.PutUint32(header[:], uint32(size))
		if _, err = conn.Write(header[:]); err != nil {
			return errResumeScanUnavailable
		}
		if _, err = io.CopyN(conn, bytes.NewReader(content[:size]), int64(size)); err != nil {
			return errResumeScanUnavailable
		}
		content = content[size:]
	}
	if _, err = conn.Write([]byte{0, 0, 0, 0}); err != nil {
		return errResumeScanUnavailable
	}
	response, err := bufio.NewReaderSize(conn, 1024).ReadSlice(0)
	if err != nil {
		return errResumeScanUnavailable
	}
	line := string(response)
	switch strings.TrimSuffix(line, "\x00") {
	case "stream: OK":
		return nil
	default:
		if strings.HasPrefix(line, "stream: ") && strings.HasSuffix(line, " FOUND\x00") {
			return errResumeRejected
		}
		return errResumeScanUnavailable
	}
}
