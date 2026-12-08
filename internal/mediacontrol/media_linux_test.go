package mediacontrol

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestMPRISRoundTrip(t *testing.T) {
	if os.Getenv("SPECTRA_TEST_MPRIS") == "" {
		t.Skip("run on an isolated D-Bus session with SPECTRA_TEST_MPRIS=1")
	}
	var options []dbus.ConnOption
	if os.Getenv("SPECTRA_TEST_MPRIS") == "anonymous-loopback" {
		if !strings.HasPrefix(os.Getenv("DBUS_SESSION_BUS_ADDRESS"), "tcp:host=127.0.0.1,") {
			t.Fatal("anonymous test connection requires the isolated loopback bus")
		}
		options = append(options, dbus.WithAuth(dbus.AuthAnonymous()))
	}
	bus, err := dbus.ConnectSessionBus(options...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bus.Close() })
	c, err := exportMPRIS(bus)
	if err != nil {
		t.Fatal(err)
	}
	client, err := dbus.ConnectSessionBus(options...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	object := client.Object(serviceName, mprisPath)
	const localPath = "/music/private-example.flac"
	id := TrackID(localPath)
	state := State{TrackID: id, Title: "Example", Artist: "Artist", Album: "Album", Status: Playing, CanPlay: true, CanSeek: true, Volume: .75}
	if err := c.Update(state); err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateTimeline(Timeline{Track: localPath, Revision: 1, Position: 2 * time.Second, Duration: 10 * time.Second, Playing: true}); err != nil {
		t.Fatal(err)
	}
	if position, err := object.GetProperty(playerInterface + ".Position"); err != nil || position.Value() != int64(2_000_000) {
		t.Fatalf("position=%v err=%v", position, err)
	}
	value, err := object.GetProperty(playerInterface + ".Metadata")
	if err != nil {
		t.Fatal(err)
	}
	metadata := value.Value().(map[string]dbus.Variant)
	if metadata["mpris:trackid"].Value() != dbus.ObjectPath(id) ||
		metadata["mpris:length"].Value() != int64(10_000_000) ||
		metadata["xesam:title"].Value() != "Example" ||
		strings.Contains(value.String(), localPath) {
		t.Fatalf("incorrect MPRIS metadata: %v", value)
	}
	for _, test := range []struct {
		method string
		args   []any
		want   Request
	}{
		{playerInterface + ".Pause", nil, Request{Command: Pause}},
		{playerInterface + ".Seek", []any{int64(-400_000)}, Request{Command: SeekRelative, Micros: -400_000}},
		{playerInterface + ".SetPosition", []any{dbus.ObjectPath(id), int64(3_000_000)}, Request{Command: SeekAbsolute, TrackID: id, Micros: 3_000_000}},
		{propertiesInterface + ".Set", []any{playerInterface, "Volume", dbus.MakeVariant(-.2)}, Request{Command: SetVolume, Volume: 0}},
		{propertiesInterface + ".Set", []any{playerInterface, "Volume", dbus.MakeVariant(1.25)}, Request{Command: SetVolume, Volume: 1.25}},
		{propertiesInterface + ".Set", []any{playerInterface, "Volume", dbus.MakeVariant(3.0)}, Request{Command: SetVolume, Volume: 1.5}},
	} {
		if err := object.Call(test.method, 0, test.args...).Err; err != nil {
			t.Fatalf("%s: %v", test.method, err)
		}
		if request, ok := c.TakeRequest(); !ok || request != test.want {
			t.Fatalf("%s: got %+v, want %+v", test.method, request, test.want)
		}
	}
	if err := object.Call(propertiesInterface+".Set", 0, playerInterface, "LoopStatus", dbus.MakeVariant("bad")).Err; err == nil {
		t.Fatal("invalid loop setting accepted")
	}
}
