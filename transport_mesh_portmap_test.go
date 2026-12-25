package nara

import (
	"errors"
	"testing"

	"tailscale.com/net/netmon"
	"tailscale.com/net/portmapper"
	"tailscale.com/util/eventbus"
)

func TestTsnetNeverAsksRouterForPorts(t *testing.T) {
	bus := eventbus.New()
	defer bus.Close()

	client := portmapper.NewClient(portmapper.Config{
		EventBus: bus,
		NetMon:   netmon.NewStatic(),
	})
	defer func() { _ = client.Close() }()

	if _, err := client.Probe(t.Context()); !errors.Is(err, portmapper.ErrPortMappingDisabled) {
		t.Errorf("expected port mapping to be disabled, got err=%v", err)
	}
}
