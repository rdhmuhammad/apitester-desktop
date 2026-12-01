package cio

import (
	"context"
	"reflect"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rdhmuhammad/apitester/pkg/elog"
	"github.com/zishang520/socket.io/servers/socket/v3"
	"github.com/zishang520/socket.io/v3/pkg/types"
)

type IO struct {
	socket *socket.Server
	ns     map[string]*NS
}

func New(server *gin.Engine) *IO {
	config := socket.DefaultServerOptions()
	config.SetPingInterval(25 * time.Second)
	config.SetPingTimeout(20 * time.Second)
	config.SetMaxHttpBufferSize(1000000)
	config.SetConnectTimeout(1000 * time.Millisecond)
	config.SetCors(&types.Cors{
		Origin:      "*",
		Credentials: true,
	})

	sc := socket.NewServer(nil, config)
	handler := gin.WrapH(sc.ServeHandler(nil))
	server.Any("/socket.io", handler)
	server.Any("/socket.io/*any", handler)

	io := &IO{
		socket: sc,
		ns:     make(map[string]*NS),
	}

	return io
}

func (io *IO) NewSpace(name string, middleware types.EventListener) *NS {
	of := io.socket.Of(name, middleware)
	ns := newNS(io, of)

	if _, ok := io.ns[name]; ok {
		elog.Panicf(elog.EIDInvalidParameter, "duplicate namespace: %s", name)
	}
	io.ns[name] = ns
	return ns
}

func (io *IO) GetSpace(name string) (*NS, bool) {
	ns, ok := io.ns[name]
	return ns, ok
}

func (io *IO) Emit(namespace string, ev string, args ...any) error {
	if io == nil {
		return nil
	}
	if ns, ok := io.GetSpace(namespace); ok {
		return ns.Emit(ev, args...)
	}
	trimmed := strings.TrimPrefix(namespace, "/")
	if ns, ok := io.GetSpace(trimmed); ok {
		return ns.Emit(ev, args...)
	}
	withSlash := "/" + trimmed
	if ns, ok := io.GetSpace(withSlash); ok {
		return ns.Emit(ev, args...)
	}
	if io.socket != nil {
		return io.socket.Of(namespace, nil).Emit(ev, args...)
	}
	return nil
}

// Shutdown closes the underlying Socket.IO server and waits up to ctx.Done().
func (io *IO) Shutdown(ctx context.Context) error {
	if io == nil || io.socket == nil {
		return nil
	}
	done := make(chan error, 1)
	io.socket.Close(func(err error) {
		done <- err
	})
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close closes the underlying Socket.IO server with a bounded 2s timeout.
func (io *IO) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return io.Shutdown(ctx)
}

// ================================ NameSpace ================================

type NS struct {
	Space        socket.Namespace
	useRoom      bool
	hub          *IO
	auth         socket.NamespaceMiddleware
	onConnect    func(n *NS, client *socket.Socket)
	onDisconnect func(n *NS, client *socket.Socket)
	onEvent      map[string]func(n *NS, client *socket.Socket, msg ...any)
}

type NSInitiate func(name string, md types.EventListener) *NS

func newNS(hub *IO, ns socket.Namespace) *NS {
	return &NS{
		Space:   ns,
		hub:     hub,
		onEvent: make(map[string]func(n *NS, client *socket.Socket, msg ...any)),
	}
}

type NSListener func(io *NS, client *socket.Socket)

type MessagePayload interface {
	From(msg ...any)
}
type NSListenerMessage[T MessagePayload] func(io *NS, client *socket.Socket, msg T)

func (n *NS) Emit(ev string, args ...any) error {
	if n == nil || n.Space == nil {
		return nil
	}
	return n.Space.Emit(ev, args...)
}

func (n *NS) UserRoom() *NS {
	n.useRoom = true
	return n
}

func (n *NS) Disconnect(md NSListener) *NS {
	n.onDisconnect = func(ns *NS, client *socket.Socket) {
		md(ns, client)
	}
	return n
}

func (n *NS) Connect(mds NSListener) *NS {
	n.onConnect = func(ns *NS, client *socket.Socket) {
		mds(ns, client)
	}
	return n
}

func (n *NS) Auth(mds socket.NamespaceMiddleware) *NS {
	n.auth = func(s *socket.Socket, f func(*socket.ExtendedError)) {
		mds(s, f)
	}
	return n
}

func (n *NS) Event(evname string, p MessagePayload, md NSListenerMessage[MessagePayload]) *NS {
	var payloadType reflect.Type
	if p != nil {
		payloadType = reflect.TypeOf(p)
	}
	n.onEvent[evname] = func(ns *NS, client *socket.Socket, msg ...any) {
		payload := p
		if payloadType != nil && payloadType.Kind() == reflect.Pointer {
			if instance, ok := reflect.New(payloadType.Elem()).Interface().(MessagePayload); ok {
				payload = instance
			}
		}

		if payload != nil {
			payload.From(msg...)
		}
		if md != nil {
			md(ns, client, payload)
		}
	}
	return n
}

func (n *NS) Build() {
	if n.auth != nil {
		n.Space.Use(n.auth)
	}
	n.Space.On("connection", func(a ...any) {
		if len(a) == 0 {
			return
		}
		client, ok := a[0].(*socket.Socket)
		if !ok || client == nil {
			return
		}
		query := client.Handshake().Query

		if n.useRoom {
			roomId := strings.TrimSpace(query.Query().Get("roomId"))
			if roomId != "" {
				client.Join(socket.Room(roomId))
			}
		}

		if n.onConnect != nil {
			n.onConnect(n, client)
		}
		for name, ev := range n.onEvent {
			client.On(name, func(msg ...any) {
				ev(n, client, msg...)
			})
		}
		client.On("disconnect", func(any ...any) {
			if n.onDisconnect != nil {
				n.onDisconnect(n, client)
			}
		})
	})
}
