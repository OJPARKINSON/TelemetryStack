package containers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

// ProxyAddr is where containers on the test network reach the telemetry service through toxiproxy.
const ProxyAddr = "toxiproxy:8666"

const proxyName = "ingest"

// NetProfile is a simulated link between the ingest CLI and the telemetry service.
type NetProfile struct {
	Name         string
	RTT          time.Duration // split evenly across both directions
	Jitter       time.Duration
	UpstreamKBps int // client → service bandwidth; 0 = unthrottled
}

// Toxiproxy is a running toxiproxy with one proxy: ProxyAddr → telemetry-service:8010.
// Latency and jitter are toxiproxy toxics (per connection, in order). Bandwidth is shaped by tc on
// toxiproxy's interface, because toxiproxy's bandwidth toxic is per connection and the ingest
// uploads over several at once, so it would let through a multiple of the intended link.
type Toxiproxy struct {
	*testcontainers.DockerContainer
	api    string
	shaper *testcontainers.DockerContainer // shares toxiproxy's network namespace, runs tc
}

func SpinUpToxiProxy(t *testing.T, ctx context.Context, nw *testcontainers.DockerNetwork) *Toxiproxy {
	const name = "e2e-toxiproxy"
	removeContainerByName(ctx, name)

	c, err := testcontainers.Run(
		ctx,
		"ghcr.io/shopify/toxiproxy:latest",
		testcontainers.WithName(name),
		testcontainers.WithExposedPorts("8474/tcp"),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("8474/tcp")),
		network.WithNetwork([]string{"toxiproxy"}, nw),
	)
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatalf("Error running Toxiproxy: %v", err)
	}

	api, err := c.PortEndpoint(ctx, "8474/tcp", "http")
	if err != nil {
		t.Fatalf("toxiproxy endpoint: %v", err)
	}
	tp := &Toxiproxy{DockerContainer: c, api: api}

	// Upstream is resolved per connection, so the service can be recreated behind the proxy.
	proxy := map[string]any{"name": proxyName, "listen": "0.0.0.0:8666", "upstream": "telemetry-service:8010", "enabled": true}
	if err := tp.call(ctx, http.MethodPost, "/proxies", proxy, nil); err != nil {
		t.Fatalf("create toxiproxy proxy: %v", err)
	}

	const shaperName = "e2e-toxiproxy-shaper"
	removeContainerByName(ctx, shaperName)
	tp.shaper, err = testcontainers.Run(
		ctx,
		"alpine:3.20",
		testcontainers.WithName(shaperName),
		testcontainers.WithCmd("sh", "-c", "apk add --no-cache iproute2-tc >/dev/null && echo shaper-ready && exec sleep infinity"),
		testcontainers.WithHostConfigModifier(func(hc *container.HostConfig) {
			hc.NetworkMode = container.NetworkMode("container:" + tp.GetContainerID())
			hc.CapAdd = append(hc.CapAdd, "NET_ADMIN")
		}),
		testcontainers.WithWaitStrategy(wait.ForLog("shaper-ready").WithStartupTimeout(2*time.Minute)),
	)
	testcontainers.CleanupContainer(t, tp.shaper)
	if err != nil {
		t.Fatalf("Error running tc shaper: %v", err)
	}
	return tp
}

// SetProfile replaces the proxy's toxics with the ones for p.
func (tp *Toxiproxy) SetProfile(ctx context.Context, p NetProfile) error {
	var existing []struct {
		Name string `json:"name"`
	}
	if err := tp.call(ctx, http.MethodGet, "/proxies/"+proxyName+"/toxics", nil, &existing); err != nil {
		return err
	}
	for _, x := range existing {
		if err := tp.call(ctx, http.MethodDelete, "/proxies/"+proxyName+"/toxics/"+x.Name, nil, nil); err != nil {
			return err
		}
	}

	if p.RTT > 0 {
		// Toxiproxy takes whole ms; round the upstream half up so a 1 ms RTT isn't lost.
		rtt, jit := p.RTT.Milliseconds(), p.Jitter.Milliseconds()
		for _, tx := range []map[string]any{
			toxic("latency_up", "latency", "upstream", map[string]any{"latency": (rtt + 1) / 2, "jitter": (jit + 1) / 2}),
			toxic("latency_down", "latency", "downstream", map[string]any{"latency": rtt / 2, "jitter": jit / 2}),
		} {
			if err := tp.call(ctx, http.MethodPost, "/proxies/"+proxyName+"/toxics", tx, nil); err != nil {
				return err
			}
		}
	}

	// Link bandwidth: tbf on toxiproxy's egress caps every connection together.
	// It also shapes the responses to ingest, which are tiny.
	cmd := "tc qdisc del dev eth0 root 2>/dev/null; true"
	if p.UpstreamKBps > 0 {
		kbit := p.UpstreamKBps * 8
		burstKB := max(32, kbit/8/250) // tbf needs burst ≥ rate/HZ
		cmd = fmt.Sprintf("tc qdisc replace dev eth0 root tbf rate %dkbit burst %dkb latency 400ms", kbit, burstKB)
	}
	code, out, err := tp.shaper.Exec(ctx, []string{"sh", "-c", cmd})
	if err != nil {
		return err
	}
	if code != 0 {
		b, _ := io.ReadAll(out)
		return fmt.Errorf("tc exited %d: %s", code, b)
	}
	return nil
}

func toxic(name, typ, stream string, attrs map[string]any) map[string]any {
	return map[string]any{"name": name, "type": typ, "stream": stream, "toxicity": 1.0, "attributes": attrs}
}

func (tp *Toxiproxy) call(ctx context.Context, method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, tp.api+path, r)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("toxiproxy %s %s: %s: %s", method, path, res.Status, data)
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}
