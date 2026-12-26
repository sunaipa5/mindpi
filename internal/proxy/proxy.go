package proxy

import (
	"bufio"
	"log"
	"net"

	"github.com/sunaipa5/mindpi/internal/dialer"
)

type Proxy struct {
	listener net.Listener
	dialer   *dialer.Dialer
}

func NewProxy(ln net.Listener, d *dialer.Dialer) *Proxy {
	return &Proxy{listener: ln, dialer: d}
}

func (p *Proxy) Serve() error {
	for {
		c, err := p.listener.Accept()
		if err != nil {
			return err
		}
		go p.handle(c)
	}
}

func (p *Proxy) handle(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	b, err := r.Peek(1)
	if err != nil {
		return
	}
	if b[0] == 0x05 {
		if err := handleSOCKS5(c, r, p.dialer); err != nil {
			log.Printf("socks5: %v", err)
		}
	} else {
		if err := handleHTTP(c, r, p.dialer); err != nil {
			log.Printf("http: %v", err)
		}
	}
}
