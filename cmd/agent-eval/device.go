package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/eclipse/paho.golang/packets"
	"github.com/eclipse/paho.golang/paho"
)

// httpProvisioner claims devices against the provisioning API.
type httpProvisioner struct {
	baseURL string
	http    *http.Client
}

// claim implements provisioner: POST /v1/provision/claim with the claim code.
func (p *httpProvisioner) claim(ctx context.Context, code, name string) (claimResult, error) {
	body, err := json.Marshal(map[string]string{"code": code, "name": name})
	if err != nil {
		return claimResult{}, fmt.Errorf("encode claim body: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(p.baseURL, "/")+"/v1/provision/claim", bytes.NewReader(body))
	if err != nil {
		return claimResult{}, fmt.Errorf("build claim request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	res, err := p.http.Do(req)
	if err != nil {
		return claimResult{}, fmt.Errorf("claim request: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return claimResult{}, fmt.Errorf("read claim response: %w", err)
	}
	var env struct {
		Data    claimResult `json:"data"`
		Message string      `json:"message"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return claimResult{}, fmt.Errorf("decode claim response: %w", err)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return claimResult{}, fmt.Errorf("claim failed: HTTP %d: %s", res.StatusCode, env.Message)
	}
	return env.Data, nil
}

// mqttSession is the part of an MQTT 5 client the eval uses; tests pass a fake.
type mqttSession interface {
	Connect(ctx context.Context, cp *paho.Connect) (*paho.Connack, error)
	Publish(ctx context.Context, p *paho.Publish) (*paho.PublishResponse, error)
	Disconnect(d *paho.Disconnect) error
}

// mqttPublisher connects a claimed device to its broker over MQTT 5 on TLS and
// publishes one telemetry reading. The wire contract matches the device SDK:
// the MQTT client id and username are the device ID, the secret is the
// password, the capability manifest goes to the reserved `capabilities` topic,
// and telemetry goes to the device-relative `telemetry` topic as
// {ts, metrics: {name: value}}. MQTT 5 carries the gateway's reason code on a
// refused CONNACK or PUBACK, so a refusal is reported by name, not as a
// timeout.
type mqttPublisher struct {
	// dial opens a session to the broker; nil means dialMQTT.
	dial func(ctx context.Context, broker endpoint) (mqttSession, error)
}

// dialMQTT opens a TLS connection to the broker and wraps it in an MQTT 5
// client.
func dialMQTT(ctx context.Context, broker endpoint) (mqttSession, error) {
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 15 * time.Second},
		Config:    &tls.Config{MinVersion: tls.VersionTLS13, ServerName: broker.Host},
	}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(broker.Host, fmt.Sprint(broker.Port)))
	if err != nil {
		return nil, err
	}
	s := &pahoSession{}
	s.Client = paho.NewClient(paho.ClientConfig{
		Conn:               packets.NewThreadSafeConn(conn),
		PacketTimeout:      20 * time.Second,
		OnServerDisconnect: s.serverDisconnected,
	})
	return s, nil
}

// pahoSession is a paho client that remembers why the broker disconnected it,
// so a publish the broker refuses with DISCONNECT rather than PUBACK is still
// named.
type pahoSession struct {
	*paho.Client
	mu           sync.Mutex
	disconnected *paho.Disconnect
}

func (s *pahoSession) serverDisconnected(d *paho.Disconnect) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.disconnected = d
}

// Publish publishes as paho does, but reports a server DISCONNECT that ended
// the publish as its refusal.
func (s *pahoSession) Publish(ctx context.Context, p *paho.Publish) (*paho.PublishResponse, error) {
	res, err := s.Client.Publish(ctx, p)
	if err != nil && res == nil {
		s.mu.Lock()
		d := s.disconnected
		s.mu.Unlock()
		if refused := disconnectRefusal(d); refused != nil {
			return nil, refused
		}
	}
	return res, err
}

// RefusedError is a CONNACK, PUBACK or DISCONNECT the broker answered with a failure
// reason code (0x80 and above).
type RefusedError struct {
	// Packet is the packet that carried the refusal: CONNACK, PUBACK or
	// DISCONNECT.
	Packet string
	// Code is the MQTT 5 reason code.
	Code byte
	// Reason is the broker's reason string, if it sent one.
	Reason string
}

func (e *RefusedError) Error() string {
	if e.Reason == "" {
		return fmt.Sprintf("mqtt %s refused: reason code 0x%02X", e.Packet, e.Code)
	}
	return fmt.Sprintf("mqtt %s refused: reason code 0x%02X: %s", e.Packet, e.Code, e.Reason)
}

// publishTelemetry implements publisher.
func (p *mqttPublisher) publishTelemetry(ctx context.Context, cred claimResult, broker endpoint, metric string, value float64, ts int64) error {
	dial := p.dial
	if dial == nil {
		dial = dialMQTT
	}
	connectCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	session, err := dial(connectCtx, broker)
	if err != nil {
		return fmt.Errorf("mqtt connect: %w", err)
	}
	ack, err := session.Connect(connectCtx, &paho.Connect{
		ClientID:     cred.DeviceID,
		Username:     cred.DeviceID,
		UsernameFlag: true,
		Password:     []byte(cred.Secret),
		PasswordFlag: true,
		KeepAlive:    30,
		CleanStart:   true,
	})
	if refused := connackRefusal(ack); refused != nil {
		return refused
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			return fmt.Errorf("mqtt connect timed out")
		}
		return fmt.Errorf("mqtt connect: %w", err)
	}
	defer func() { _ = session.Disconnect(&paho.Disconnect{ReasonCode: 0}) }()

	if err := publishReading(func(topic string, payload []byte) error {
		pubCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		res, err := session.Publish(pubCtx, &paho.Publish{Topic: topic, QoS: 1, Payload: payload})
		if refused := pubackRefusal(res); refused != nil {
			return refused
		}
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
				return fmt.Errorf("mqtt publish timed out")
			}
			return err
		}
		return nil
	}, metric, value, ts); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

// connackRefusal names a CONNACK that refused the session, or returns nil.
func connackRefusal(ack *paho.Connack) error {
	if ack == nil || ack.ReasonCode < 0x80 {
		return nil
	}
	refused := &RefusedError{Packet: "CONNACK", Code: ack.ReasonCode}
	if ack.Properties != nil {
		refused.Reason = ack.Properties.ReasonString
	}
	return refused
}

// disconnectRefusal names a server DISCONNECT with a failure reason code, or
// returns nil.
func disconnectRefusal(d *paho.Disconnect) error {
	if d == nil || d.ReasonCode < 0x80 {
		return nil
	}
	refused := &RefusedError{Packet: "DISCONNECT", Code: d.ReasonCode}
	if d.Properties != nil {
		refused.Reason = d.Properties.ReasonString
	}
	return refused
}

// pubackRefusal names a PUBACK that refused the publish, or returns nil.
func pubackRefusal(res *paho.PublishResponse) error {
	if res == nil || res.ReasonCode < 0x80 {
		return nil
	}
	refused := &RefusedError{Packet: "PUBACK", Code: res.ReasonCode}
	if res.Properties != nil {
		refused.Reason = res.Properties.ReasonString
	}
	return refused
}

// qos1Publish publishes one payload on a device topic at QoS 1 and returns
// once the broker has acknowledged it.
type qos1Publish func(topic string, payload []byte) error

// publishReading declares the eval's metric as a sensor capability, then
// publishes the reading. A gateway that enforces manifests refuses a
// session's readings until its manifest arrives, so the order matters.
func publishReading(publish qos1Publish, metric string, value float64, ts int64) error {
	manifest, err := json.Marshal(capabilityManifest(metric))
	if err != nil {
		return fmt.Errorf("encode capability manifest: %w", err)
	}
	if err := publish("capabilities", manifest); err != nil {
		return fmt.Errorf("declare capabilities: %w", err)
	}
	reading, err := json.Marshal(map[string]any{
		"ts":      ts,
		"metrics": map[string]float64{metric: value},
	})
	if err != nil {
		return fmt.Errorf("encode telemetry: %w", err)
	}
	if err := publish("telemetry", reading); err != nil {
		return fmt.Errorf("publish telemetry: %w", err)
	}
	return nil
}

// capabilityManifest is the manifest the device SDKs build for one sensor
// that reports a telemetry metric: {capabilities: [{key, type, config}]}.
func capabilityManifest(metric string) map[string]any {
	return map[string]any{
		"capabilities": []map[string]any{{
			"key":    metric,
			"type":   "sensor",
			"config": map[string]string{"metric": metric},
		}},
	}
}
