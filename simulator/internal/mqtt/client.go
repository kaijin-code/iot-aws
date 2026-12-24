package mqtt

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
)

type Options struct {
	Endpoint  string
	ClientID  string
	TLSConfig *tls.Config
	KeepAlive time.Duration
	OnMessage func(topic string, payload []byte)
}

type Client struct {
	inner paho.Client
	lost  chan error
}

func LoadTLSConfig(caFile, certFile, keyFile, serverName string) (*tls.Config, error) {
	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("read CA file: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("no valid certificate in %s", caFile)
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("load client key pair: %w", err)
	}
	return &tls.Config{
		RootCAs:      pool,
		Certificates: []tls.Certificate{cert},
		ServerName:   serverName,
		MinVersion:   tls.VersionTLS12,
	}, nil
}

func brokerURL(endpoint string) string {
	host, port, err := net.SplitHostPort(endpoint)
	if err != nil {
		host = endpoint
		port = "8883"
	}
	return "ssl://" + net.JoinHostPort(host, port)
}

func New(opts Options) *Client {
	keepAlive := opts.KeepAlive
	if keepAlive <= 0 {
		keepAlive = 30 * time.Second
	}
	c := &Client{lost: make(chan error, 1)}
	pahoOpts := paho.NewClientOptions().
		AddBroker(brokerURL(opts.Endpoint)).
		SetClientID(opts.ClientID).
		SetTLSConfig(opts.TLSConfig).
		SetProtocolVersion(4).
		SetCleanSession(true).
		SetKeepAlive(keepAlive).
		SetConnectTimeout(10 * time.Second).
		SetWriteTimeout(10 * time.Second).
		SetAutoReconnect(false).
		SetConnectionLostHandler(func(_ paho.Client, err error) {
			select {
			case c.lost <- err:
			default:
			}
		})
	if opts.OnMessage != nil {
		pahoOpts.SetDefaultPublishHandler(func(_ paho.Client, msg paho.Message) {
			payload := append([]byte(nil), msg.Payload()...)
			opts.OnMessage(msg.Topic(), payload)
		})
	}
	c.inner = paho.NewClient(pahoOpts)
	return c
}

func (c *Client) Connect(ctx context.Context) error {
	token := c.inner.Connect()
	timeout := 15 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		if d := time.Until(deadline); d < timeout {
			timeout = d
		}
	}
	if !token.WaitTimeout(timeout) {
		return errors.New("connect timeout")
	}
	return token.Error()
}

func (c *Client) Publish(ctx context.Context, topic string, payload []byte) error {
	token := c.inner.Publish(topic, 1, false, payload)
	timeout := 10 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		if d := time.Until(deadline); d < timeout {
			timeout = d
		}
	}
	if !token.WaitTimeout(timeout) {
		return errors.New("publish timeout")
	}
	return token.Error()
}

func (c *Client) Subscribe(ctx context.Context, topicFilter string, qos byte) error {
	token := c.inner.Subscribe(topicFilter, qos, nil)
	timeout := 10 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		if d := time.Until(deadline); d < timeout {
			timeout = d
		}
	}
	if !token.WaitTimeout(timeout) {
		return errors.New("subscribe timeout")
	}
	return token.Error()
}

func (c *Client) Lost() <-chan error { return c.lost }

func (c *Client) Disconnect() {
	if c.inner.IsConnected() {
		c.inner.Disconnect(250)
	}
}
