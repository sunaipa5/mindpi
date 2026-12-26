package proxy

import (
	"io"
	"net"
)

func pipe(a net.Conn, ar io.Reader, b net.Conn) {
	done := make(chan struct{}, 2)
	go func() {
		io.Copy(b, ar)
		if cw, ok := b.(interface{ CloseWrite() error }); ok {
			cw.CloseWrite()
		}
		done <- struct{}{}
	}()
	go func() {
		io.Copy(a, b)
		if cw, ok := a.(interface{ CloseWrite() error }); ok {
			cw.CloseWrite()
		}
		done <- struct{}{}
	}()
	<-done
	<-done
}
