package proxy

import (
	"context"
	"errors"
	"testing"

	"go.viam.com/rdk/components/board"
	"go.viam.com/rdk/components/generic"
	toggleswitch "go.viam.com/rdk/components/switch"
	"go.viam.com/rdk/logging"
	"go.viam.com/rdk/resource"
	"go.viam.com/rdk/testutils/inject"
	"go.viam.com/test"
)

func TestValidate(t *testing.T) {
	valid := Position{Name: "open", Resource: "gripper", API: "DoCommand"}
	for _, tc := range []struct {
		name      string
		positions []Position
		wantErr   bool
	}{
		{"valid", []Position{
			valid,
			{Name: "close", Resource: "gripper", API: "DoCommand"},
			{Name: "shut", Resource: "valve", API: "DoCommand"},
		}, false},
		{"no positions", nil, true},
		{"missing name", []Position{{Resource: "gripper", API: "DoCommand"}}, true},
		{"reserved name", []Position{{Name: UnknownPositionLabel, Resource: "gripper", API: "DoCommand"}}, true},
		{"duplicate name", []Position{valid, valid}, true},
		{"missing resource", []Position{{Name: "open", API: "DoCommand"}}, true},
		{"unsupported api", []Position{{Name: "open", Resource: "gripper", API: "Move"}}, true},
		{"gpio", []Position{
			{Name: "on", Resource: "gripper", API: "SetGPIO", Inputs: map[string]any{"pin": "15", "high": true}},
			{Name: "off", Resource: "valve", API: "SetGPIO", Inputs: map[string]any{"pin": "15", "high": false}},
		}, false},
		{"gpio missing pin", []Position{{Name: "on", Resource: "gripper", API: "SetGPIO", Inputs: map[string]any{"high": true}}}, true},
		{"gpio missing high", []Position{{Name: "on", Resource: "gripper", API: "SetGPIO", Inputs: map[string]any{"pin": "15"}}}, true},
		{"gpio high not bool", []Position{{Name: "on", Resource: "gripper", API: "SetGPIO", Inputs: map[string]any{"pin": "15", "high": "yes"}}}, true},
		{"gpio unknown input", []Position{{Name: "on", Resource: "gripper", API: "SetGPIO", Inputs: map[string]any{"pin": "15", "high": true, "active_low": true}}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deps, _, err := (&Config{Positions: tc.positions}).Validate("components.0")
			if tc.wantErr {
				test.That(t, err, test.ShouldNotBeNil)
				return
			}
			test.That(t, err, test.ShouldBeNil)
			test.That(t, deps, test.ShouldResemble, []string{"gripper", "valve"})
		})
	}
}

func newTestSwitch(t *testing.T, doFunc func(context.Context, map[string]any) (map[string]any, error)) toggleswitch.Switch {
	t.Helper()
	downstream := inject.NewGenericComponent("gripper")
	downstream.DoFunc = doFunc
	deps := resource.Dependencies{generic.Named("gripper"): downstream}
	conf := &Config{Positions: []Position{
		{Name: "open", Resource: "gripper", API: "DoCommand", Inputs: map[string]any{"command": "open"}},
		{Name: "close", Resource: "gripper", API: "DoCommand", Inputs: map[string]any{"command": "close"}},
	}}
	sw, err := NewProxySwitch(deps, toggleswitch.Named("sw"), conf, logging.NewTestLogger(t))
	test.That(t, err, test.ShouldBeNil)
	return sw
}

func TestSetPosition(t *testing.T) {
	ctx := context.Background()
	var received []map[string]any
	sw := newTestSwitch(t, func(_ context.Context, cmd map[string]any) (map[string]any, error) {
		received = append(received, cmd)
		return nil, nil
	})

	n, labels, err := sw.GetNumberOfPositions(ctx, nil)
	test.That(t, err, test.ShouldBeNil)
	test.That(t, n, test.ShouldEqual, 3)
	test.That(t, labels, test.ShouldResemble, []string{"unknown", "open", "close"})

	pos, _ := sw.GetPosition(ctx, nil)
	test.That(t, pos, test.ShouldEqual, UnknownPosition)

	test.That(t, sw.SetPosition(ctx, 2, nil), test.ShouldBeNil)
	pos, _ = sw.GetPosition(ctx, nil)
	test.That(t, pos, test.ShouldEqual, 2)
	test.That(t, received, test.ShouldResemble, []map[string]any{{"command": "close"}})

	test.That(t, sw.SetPosition(ctx, UnknownPosition, nil), test.ShouldBeNil)
	pos, _ = sw.GetPosition(ctx, nil)
	test.That(t, pos, test.ShouldEqual, UnknownPosition)
	test.That(t, received, test.ShouldHaveLength, 1)

	test.That(t, sw.SetPosition(ctx, 3, nil), test.ShouldNotBeNil)
}

func TestSetPositionFailureBecomesUnknown(t *testing.T) {
	ctx := context.Background()
	fail := false
	sw := newTestSwitch(t, func(context.Context, map[string]any) (map[string]any, error) {
		if fail {
			return nil, errors.New("boom")
		}
		return nil, nil
	})

	test.That(t, sw.SetPosition(ctx, 1, nil), test.ShouldBeNil)
	fail = true
	test.That(t, sw.SetPosition(ctx, 2, nil), test.ShouldNotBeNil)
	pos, _ := sw.GetPosition(ctx, nil)
	test.That(t, pos, test.ShouldEqual, UnknownPosition)
}

func TestSetPositionByLabel(t *testing.T) {
	ctx := context.Background()
	var received []map[string]any
	sw := newTestSwitch(t, func(_ context.Context, cmd map[string]any) (map[string]any, error) {
		received = append(received, cmd)
		return nil, nil
	})

	resp, err := sw.DoCommand(ctx, map[string]any{"set_position_by_label": "close"})
	test.That(t, err, test.ShouldBeNil)
	test.That(t, resp, test.ShouldResemble, map[string]any{"position": uint32(2)})
	test.That(t, received, test.ShouldResemble, []map[string]any{{"command": "close"}})

	resp, err = sw.DoCommand(ctx, map[string]any{"set_position_by_label": UnknownPositionLabel})
	test.That(t, err, test.ShouldBeNil)
	test.That(t, resp, test.ShouldResemble, map[string]any{"position": UnknownPosition})
	test.That(t, received, test.ShouldHaveLength, 1)

	for _, cmd := range []map[string]any{
		{"set_position_by_label": "missing"},
		{"set_position_by_label": 2},
		{"other": "close"},
	} {
		_, err = sw.DoCommand(ctx, cmd)
		test.That(t, err, test.ShouldNotBeNil)
	}
}

func TestSetGPIO(t *testing.T) {
	ctx := context.Background()
	var sets []bool
	pin := &inject.GPIOPin{SetFunc: func(_ context.Context, high bool, _ map[string]any) error {
		sets = append(sets, high)
		return nil
	}}
	b := inject.NewBoard("pi-board")
	b.GPIOPinByNameFunc = func(name string) (board.GPIOPin, error) {
		if name != "15" {
			return nil, errors.New("no such pin")
		}
		return pin, nil
	}
	deps := resource.Dependencies{board.Named("pi-board"): b}
	gpioPosition := func(name, pin string, high bool) Position {
		return Position{Name: name, Resource: "pi-board", API: "SetGPIO", Inputs: map[string]any{"pin": pin, "high": high}}
	}

	sw, err := NewProxySwitch(deps, toggleswitch.Named("sw"), &Config{Positions: []Position{
		gpioPosition("off", "15", false),
		gpioPosition("on", "15", true),
	}}, logging.NewTestLogger(t))
	test.That(t, err, test.ShouldBeNil)
	test.That(t, sw.SetPosition(ctx, 2, nil), test.ShouldBeNil)
	test.That(t, sw.SetPosition(ctx, 1, nil), test.ShouldBeNil)
	test.That(t, sets, test.ShouldResemble, []bool{true, false})

	_, err = NewProxySwitch(deps, toggleswitch.Named("sw"), &Config{Positions: []Position{
		gpioPosition("on", "99", true),
	}}, logging.NewTestLogger(t))
	test.That(t, err, test.ShouldNotBeNil)

	notBoard := resource.Dependencies{generic.Named("pi-board"): inject.NewGenericComponent("pi-board")}
	_, err = NewProxySwitch(notBoard, toggleswitch.Named("sw"), &Config{Positions: []Position{
		gpioPosition("on", "15", true),
	}}, logging.NewTestLogger(t))
	test.That(t, err, test.ShouldNotBeNil)
}

func TestMissingDependency(t *testing.T) {
	conf := &Config{Positions: []Position{{Name: "open", Resource: "gripper", API: "DoCommand"}}}
	_, err := NewProxySwitch(resource.Dependencies{}, toggleswitch.Named("sw"), conf, logging.NewTestLogger(t))
	test.That(t, err, test.ShouldNotBeNil)
}
