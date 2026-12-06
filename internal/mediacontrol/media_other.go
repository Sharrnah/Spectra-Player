//go:build !linux && (!windows || !cgo)

package mediacontrol

import "fyne.io/fyne/v2"

// Controller is a no-op on platforms without Windows system controls.
type Controller struct{}

func Open(fyne.Window) (*Controller, error) { return nil, nil }
func (*Controller) Update(State) error      { return nil }
func (*Controller) Take() (Command, bool)   { return 0, false }
func (*Controller) Close()                  {}

func (*Controller) UpdateTimeline(Timeline) error { return nil }

func (c *Controller) TakeRequest() (Request, bool) { return Request{}, false }
