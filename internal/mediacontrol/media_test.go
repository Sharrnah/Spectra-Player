package mediacontrol

import "testing"

func TestUnavailableController(t *testing.T) {
	var ctrl *Controller
	if err := ctrl.Update(State{Title: "test", Status: Playing}); err != nil {
		t.Fatal(err)
	}
	if command, ok := ctrl.Take(); command != 0 || ok {
		t.Fatalf("unexpected command: %v (%v)", command, ok)
	}
	ctrl.Close()
}
