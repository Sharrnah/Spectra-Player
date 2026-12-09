package mediacontrol

import (
	"fmt"
	"math"
	"os"
	"reflect"
	"strconv"

	"example.local/spectra-player/internal/playbackvolume"

	"fyne.io/fyne/v2"
	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	serviceName         = "org.mpris.MediaPlayer2.spectra_player"
	mprisPath           = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	rootInterface       = "org.mpris.MediaPlayer2"
	playerInterface     = rootInterface + ".Player"
	propertiesInterface = "org.freedesktop.DBus.Properties"
)

type Controller struct {
	bus       *dbus.Conn
	props     *prop.Properties
	requests  chan Request
	timeline  Timeline
	state     State
	published map[string]any
}

func Open(fyne.Window) (*Controller, error) {
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("Linux media controls: %w", err)
	}
	c, err := exportMPRIS(bus)
	if err != nil {
		_ = bus.Close()
		return nil, fmt.Errorf("Linux media controls: %w", err)
	}
	return c, nil
}

func exportMPRIS(bus *dbus.Conn) (*Controller, error) {
	c := &Controller{bus: bus, requests: make(chan Request, 32), published: make(map[string]any)}
	root, player := mprisRoot{c}, mprisPlayer{c}
	constant := func(value any) *prop.Prop { return &prop.Prop{Value: value, Emit: prop.EmitConst} }
	dynamic := func(value any) *prop.Prop { return &prop.Prop{Value: value, Emit: prop.EmitFalse} }
	writable := func(value any, callback func(any) *dbus.Error) *prop.Prop {
		return &prop.Prop{Value: value, Writable: true, Emit: prop.EmitFalse, Callback: func(change *prop.Change) *dbus.Error {
			return callback(change.Value)
		}}
	}
	var err error
	c.props, err = prop.Export(bus, mprisPath, prop.Map{
		rootInterface: {
			"Identity": constant("Spectra Player"), "CanQuit": constant(false),
			"CanRaise": constant(true), "HasTrackList": constant(false),
			"SupportedUriSchemes": constant([]string{}), "SupportedMimeTypes": constant([]string{}),
		},
		playerInterface: {
			"PlaybackStatus": dynamic("Stopped"),
			"Metadata":       dynamic(map[string]dbus.Variant{}),
			"Position":       dynamic(int64(0)),
			"MinimumRate":    constant(1.0), "MaximumRate": constant(1.0),
			"Rate": writable(1.0, func(v any) *dbus.Error {
				if v.(float64) == 1 {
					return nil
				}
				return unsupported("Only normal speed is supported")
			}),
			"CanControl": constant(true),
			"CanGoNext":  dynamic(false), "CanGoPrevious": dynamic(false),
			"CanPlay": dynamic(false), "CanPause": dynamic(false), "CanSeek": dynamic(false),
			"Volume": writable(playbackvolume.Default, func(v any) *dbus.Error {
				value := v.(float64)
				if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > playbackvolume.Max {
					return invalid("Volume must be finite and within the supported range")
				}
				return c.enqueue(Request{Command: SetVolume, Volume: value})
			}),
			"Shuffle": writable(false, func(v any) *dbus.Error {
				return c.enqueue(Request{Command: SetShuffle, Shuffle: v.(bool)})
			}),
			"LoopStatus": writable("None", func(v any) *dbus.Error {
				value := v.(string)
				switch value {
				case "None", "Track", "Playlist":
					return c.enqueue(Request{Command: SetLoop, Loop: value})
				default:
					return invalid("Unknown loop mode")
				}
			}),
		},
	})
	if err != nil {
		return nil, err
	}
	if err := bus.Export(&root, mprisPath, rootInterface); err != nil {
		return nil, err
	}
	if err := bus.ExportWithMap(&player, map[string]string{"SeekOffset": "Seek"}, mprisPath, playerInterface); err != nil {
		return nil, err
	}
	methods := introspect.Methods(&player)
	for i := range methods {
		if methods[i].Name == "SeekOffset" {
			methods[i].Name = "Seek"
		}
	}
	if err := bus.Export(&mprisProperties{c.props}, mprisPath, propertiesInterface); err != nil {
		return nil, err
	}
	node := &introspect.Node{Name: string(mprisPath), Interfaces: []introspect.Interface{
		{Name: rootInterface, Methods: introspect.Methods(&root), Properties: c.props.Introspection(rootInterface)},
		{Name: playerInterface, Methods: methods, Properties: playerProperties(c.props),
			Signals: []introspect.Signal{{Name: "Seeked", Args: []introspect.Arg{{Name: "Position", Type: "x"}}}}},
		prop.IntrospectData, introspect.IntrospectData,
	}}
	if err := bus.Export(introspect.NewIntrospectable(node), mprisPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return nil, err
	}
	reply, err := bus.RequestName(serviceName, dbus.NameFlagDoNotQueue)
	if err == nil && reply != dbus.RequestNameReplyPrimaryOwner {
		reply, err = bus.RequestName(serviceName+".instance"+strconv.Itoa(os.Getpid()), dbus.NameFlagDoNotQueue)
	}
	if err != nil {
		return nil, err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		return nil, fmt.Errorf("could not register an MPRIS bus name")
	}
	return c, nil
}

// We update related values first, then emit one signal without asking
// prop.SetMust to send on a connection that could have just closed.
func playerProperties(props *prop.Properties) []introspect.Property {
	result := props.Introspection(playerInterface)
	for i := range result {
		switch result[i].Name {
		case "Position", "CanControl", "MinimumRate", "MaximumRate", "Rate":
		default:
			result[i].Annotations = []introspect.Annotation{{Name: "org.freedesktop.DBus.Property.EmitsChangedSignal", Value: "true"}}
		}
	}
	return result
}

func (c *Controller) enqueue(r Request) *dbus.Error {
	select {
	case c.requests <- r:
		return nil
	default:
		return dbus.NewError("org.freedesktop.DBus.Error.LimitsExceeded", []any{"Media command queue is full"})
	}
}

func (c *Controller) TakeRequest() (Request, bool) {
	if c != nil {
		select {
		case r := <-c.requests:
			return r, true
		default:
		}
	}
	return Request{}, false
}

func (c *Controller) Take() (Command, bool) {
	r, ok := c.TakeRequest()
	return r.Command, ok
}

func (c *Controller) Close() {
	if c != nil {
		_ = c.bus.Close()
	}
}

func (c *Controller) Update(state State) error {
	if c == nil {
		return nil
	}
	if state == c.state && len(c.published) != 0 {
		return nil
	}
	c.state = state
	return c.publish()
}

func (c *Controller) UpdateTimeline(next Timeline) error {
	if c == nil {
		return nil
	}
	previous := c.timeline
	c.timeline = next
	if next.Position != previous.Position {
		c.props.SetMust(playerInterface, "Position", max(int64(0), next.Position.Microseconds()))
	}
	if next.Track != previous.Track || next.Duration != previous.Duration {
		if err := c.publish(); err != nil {
			return err
		}
	}
	if next.Track != "" && next.Track == previous.Track && next.Revision != previous.Revision && next.Position != previous.Position {
		return c.bus.Emit(mprisPath, playerInterface+".Seeked", next.Position.Microseconds())
	}
	return nil
}

// MPRIS Position is read directly, never included in PropertiesChanged.
func (c *Controller) publish() error {
	s := c.state
	status := "Stopped"
	if s.Status == Playing {
		status = "Playing"
	} else if s.Status == Paused {
		status = "Paused"
	}
	metadata := make(map[string]dbus.Variant)
	if s.TrackID != "" && s.TrackID != noTrackID {
		metadata["mpris:trackid"] = dbus.MakeVariant(dbus.ObjectPath(s.TrackID))
		metadata["xesam:title"] = dbus.MakeVariant(s.Title)
		if s.Artist != "" {
			metadata["xesam:artist"] = dbus.MakeVariant([]string{s.Artist})
		}
		if s.Album != "" {
			metadata["xesam:album"] = dbus.MakeVariant(s.Album)
		}
		if c.timeline.Duration > 0 && TrackID(c.timeline.Track) == s.TrackID {
			metadata["mpris:length"] = dbus.MakeVariant(c.timeline.Duration.Microseconds())
		}
	}
	loop := s.Loop
	if loop == "" {
		loop = "None"
	}
	changed := map[string]dbus.Variant{}
	for name, value := range map[string]any{
		"PlaybackStatus": status, "Metadata": metadata, "CanPlay": s.CanPlay,
		"CanPause": s.CanPause, "CanGoNext": s.CanNext, "CanGoPrevious": s.CanPrevious,
		"CanSeek": s.CanSeek, "Volume": s.Volume, "Shuffle": s.Shuffle, "LoopStatus": loop,
	} {
		if !reflect.DeepEqual(c.published[name], value) {
			c.published[name] = value
			c.props.SetMust(playerInterface, name, value)
			changed[name] = dbus.MakeVariant(value)
		}
	}
	if len(changed) != 0 {
		return c.bus.Emit(mprisPath, propertiesInterface+".PropertiesChanged", playerInterface, changed, []string{})
	}
	return nil
}

func invalid(message string) *dbus.Error {
	return dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", []any{message})
}
func unsupported(message string) *dbus.Error {
	return dbus.NewError("org.freedesktop.DBus.Error.NotSupported", []any{message})
}

// MPRIS maps negative volume to silence. Apply the same range as the slider
// before godbus stores the requested gain.
type mprisProperties struct{ *prop.Properties }

func (p *mprisProperties) Set(iface, name string, value dbus.Variant) *dbus.Error {
	if iface == playerInterface && name == "Volume" {
		if volume, ok := value.Value().(float64); ok && !math.IsNaN(volume) && !math.IsInf(volume, 0) {
			value = dbus.MakeVariant(playbackvolume.Clamp(volume))
		}
	}
	return p.Properties.Set(iface, name, value)
}

type mprisRoot struct{ controller *Controller }

func (r *mprisRoot) Raise() *dbus.Error { return r.controller.enqueue(Request{Command: Raise}) }
func (*mprisRoot) Quit() *dbus.Error    { return unsupported("Close Spectra Player in its window") }

type mprisPlayer struct{ controller *Controller }

func (p *mprisPlayer) Play() *dbus.Error  { return p.controller.enqueue(Request{Command: Play}) }
func (p *mprisPlayer) Pause() *dbus.Error { return p.controller.enqueue(Request{Command: Pause}) }
func (p *mprisPlayer) PlayPause() *dbus.Error {
	return p.controller.enqueue(Request{Command: PlayPause})
}
func (p *mprisPlayer) Stop() *dbus.Error     { return p.controller.enqueue(Request{Command: Stop}) }
func (p *mprisPlayer) Next() *dbus.Error     { return p.controller.enqueue(Request{Command: Next}) }
func (p *mprisPlayer) Previous() *dbus.Error { return p.controller.enqueue(Request{Command: Previous}) }
func (p *mprisPlayer) SeekOffset(offset int64) *dbus.Error {
	return p.controller.enqueue(Request{Command: SeekRelative, Micros: offset})
}
func (p *mprisPlayer) SetPosition(id dbus.ObjectPath, position int64) *dbus.Error {
	return p.controller.enqueue(Request{Command: SeekAbsolute, TrackID: string(id), Micros: position})
}
func (*mprisPlayer) OpenUri(string) *dbus.Error {
	return unsupported("Open local files from the player")
}
