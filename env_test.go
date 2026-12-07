package proxy

import (
	"context"
	"testing"

	"go.viam.com/rdk/components/generic"
	toggleswitch "go.viam.com/rdk/components/switch"
	"go.viam.com/rdk/logging"
	"go.viam.com/rdk/resource"
	"go.viam.com/rdk/testutils/inject"
	"go.viam.com/test"
)

func TestExpandInputs(t *testing.T) {
	t.Setenv("PROXY_TEST_HOST", "robot-1.local")
	t.Setenv("PROXY_TEST_EMPTY", "")

	got, err := expandInputs(map[string]any{
		"client_id": "${PROXY_TEST_HOST}",
		"nested":    map[string]any{"list": []any{"a-${PROXY_TEST_HOST}-b", 3.0}},
		"plain":     "$PROXY_TEST_HOST costs $5",
		"flag":      true,
	})
	test.That(t, err, test.ShouldBeNil)
	test.That(t, got, test.ShouldResemble, map[string]any{
		"client_id": "robot-1.local",
		"nested":    map[string]any{"list": []any{"a-robot-1.local-b", 3.0}},
		"plain":     "$PROXY_TEST_HOST costs $5", // only the ${NAME} form expands
		"flag":      true,
	})

	for _, ref := range []string{"${PROXY_TEST_UNSET}", "${PROXY_TEST_EMPTY}"} {
		_, err = expandInputs(map[string]any{"nested": []any{ref}})
		test.That(t, err, test.ShouldNotBeNil)
	}
}

func TestEnvExpandedIntoDoCommand(t *testing.T) {
	t.Setenv("PROXY_TEST_HOST", "robot-1.local")
	var received []map[string]any
	downstream := inject.NewGenericComponent("vacuum")
	downstream.DoFunc = func(_ context.Context, cmd map[string]any) (map[string]any, error) {
		received = append(received, cmd)
		return nil, nil
	}
	conf := &Config{Positions: []Position{{
		Name: "on", Resource: "vacuum", API: "DoCommand",
		Inputs: map[string]any{"command": "acquire", "client_id": "${PROXY_TEST_HOST}"},
	}}}

	_, _, err := conf.Validate("components.0")
	test.That(t, err, test.ShouldBeNil)
	sw, err := NewProxySwitch(resource.Dependencies{generic.Named("vacuum"): downstream},
		toggleswitch.Named("sw"), conf, logging.NewTestLogger(t))
	test.That(t, err, test.ShouldBeNil)
	test.That(t, sw.SetPosition(context.Background(), 1, nil), test.ShouldBeNil)
	test.That(t, received, test.ShouldResemble, []map[string]any{{"command": "acquire", "client_id": "robot-1.local"}})

	conf.Positions[0].Inputs["client_id"] = "${PROXY_TEST_UNSET}"
	_, _, err = conf.Validate("components.0")
	test.That(t, err, test.ShouldNotBeNil)
}
