package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"go.viam.com/rdk/components/board"
	toggleswitch "go.viam.com/rdk/components/switch"
	"go.viam.com/rdk/logging"
	"go.viam.com/rdk/resource"
)

// ProxySwitch is a switch whose positions each trigger a call on another resource.
var ProxySwitch = resource.NewModel("viam", "proxy", "proxy_switch")

// UnknownPosition is position 0: selecting it makes no downstream call and only records
// that the real state is not known.
const (
	UnknownPosition      uint32 = 0
	UnknownPositionLabel        = "unknown"
)

func init() {
	resource.RegisterComponent(toggleswitch.API, ProxySwitch,
		resource.Registration[toggleswitch.Switch, *Config]{
			Constructor: newProxySwitch,
		},
	)
}

type action func(ctx context.Context) error

// api turns a position's inputs into a call on its target resource. validate runs at config
// validation, before the target exists; bind runs at construction, once the target is resolved.
type api struct {
	validate func(inputs map[string]any) error
	bind     func(target resource.Resource, inputs map[string]any) (action, error)
}

var apis = map[string]api{
	"DoCommand": {
		validate: func(map[string]any) error { return nil },
		bind: func(target resource.Resource, inputs map[string]any) (action, error) {
			return func(ctx context.Context) error {
				_, err := target.DoCommand(ctx, inputs)
				return err
			}, nil
		},
	},
	"SetGPIO": {
		validate: func(inputs map[string]any) error {
			_, err := parseGPIOInputs(inputs)
			return err
		},
		bind: bindGPIO,
	},
}

type gpioInputs struct {
	pin  string
	high bool
}

func parseGPIOInputs(inputs map[string]any) (gpioInputs, error) {
	raw, err := json.Marshal(inputs)
	if err != nil {
		return gpioInputs{}, err
	}
	var in struct {
		Pin  string `json:"pin"`
		High *bool  `json:"high"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return gpioInputs{}, err
	}
	switch {
	case in.Pin == "":
		return gpioInputs{}, errors.New("pin is required")
	case in.High == nil:
		return gpioInputs{}, errors.New("high is required")
	}
	return gpioInputs{pin: in.Pin, high: *in.High}, nil
}

func bindGPIO(target resource.Resource, inputs map[string]any) (action, error) {
	in, err := parseGPIOInputs(inputs)
	if err != nil {
		return nil, err
	}
	b, ok := target.(board.Board)
	if !ok {
		return nil, fmt.Errorf("resource %q is not a board", target.Name().ShortName())
	}
	pin, err := b.GPIOPinByName(in.pin)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context) error {
		return pin.Set(ctx, in.high, nil)
	}, nil
}

// Position is one selectable switch position and the call it makes downstream.
type Position struct {
	Name     string         `json:"name"`
	Resource string         `json:"resource"`
	API      string         `json:"api"`
	Inputs   map[string]any `json:"inputs,omitempty"`
}

// Config lists the switch positions in order; they occupy indices 1..n, after "unknown" at 0.
type Config struct {
	Positions []Position `json:"positions"`
}

// Validate checks every position and returns the targeted resources as required dependencies.
func (cfg *Config) Validate(path string) ([]string, []string, error) {
	if len(cfg.Positions) == 0 {
		return nil, nil, resource.NewConfigValidationFieldRequiredError(path, "positions")
	}
	names := map[string]bool{UnknownPositionLabel: true}
	resources := map[string]bool{}
	var deps []string
	for i, p := range cfg.Positions {
		field := fmt.Sprintf("%s.positions.%d", path, i)
		a, supported := apis[p.API]
		switch {
		case p.Name == "":
			return nil, nil, resource.NewConfigValidationFieldRequiredError(field, "name")
		case names[p.Name]:
			return nil, nil, fmt.Errorf("%s: position name %q is reserved or duplicated", field, p.Name)
		case p.Resource == "":
			return nil, nil, resource.NewConfigValidationFieldRequiredError(field, "resource")
		case !supported:
			return nil, nil, fmt.Errorf("%s: unsupported api %q", field, p.API)
		}
		inputs, err := expandInputs(p.Inputs)
		if err != nil {
			return nil, nil, fmt.Errorf("%s.inputs: %w", field, err)
		}
		if err := a.validate(inputs); err != nil {
			return nil, nil, fmt.Errorf("%s.inputs: %w", field, err)
		}
		names[p.Name] = true
		if !resources[p.Resource] {
			resources[p.Resource] = true
			deps = append(deps, p.Resource)
		}
	}
	return deps, nil, nil
}

type target struct {
	position Position
	act      action
}

type proxySwitch struct {
	resource.AlwaysRebuild
	resource.TriviallyCloseable
	resource.Named

	logger  logging.Logger
	targets []target

	mu       sync.Mutex
	position uint32
}

func newProxySwitch(
	ctx context.Context, deps resource.Dependencies, rawConf resource.Config, logger logging.Logger,
) (toggleswitch.Switch, error) {
	conf, err := resource.NativeConfig[*Config](rawConf)
	if err != nil {
		return nil, err
	}
	return NewProxySwitch(deps, rawConf.ResourceName(), conf, logger)
}

// NewProxySwitch builds a proxy switch from an already validated config. It starts at the
// unknown position.
func NewProxySwitch(
	deps resource.Dependencies, name resource.Name, conf *Config, logger logging.Logger,
) (toggleswitch.Switch, error) {
	targets := make([]target, len(conf.Positions))
	for i, p := range conf.Positions {
		res, err := lookupByShortName(deps, p.Resource)
		if err != nil {
			return nil, fmt.Errorf("position %q: %w", p.Name, err)
		}
		inputs, err := expandInputs(p.Inputs)
		if err != nil {
			return nil, fmt.Errorf("position %q: %w", p.Name, err)
		}
		act, err := apis[p.API].bind(res, inputs)
		if err != nil {
			return nil, fmt.Errorf("position %q: %w", p.Name, err)
		}
		targets[i] = target{position: p, act: act}
	}
	return &proxySwitch{
		Named:   name.AsNamed(),
		logger:  logger,
		targets: targets,
	}, nil
}

func lookupByShortName(deps resource.Dependencies, shortName string) (resource.Resource, error) {
	for n, r := range deps {
		if n.ShortName() == shortName {
			return r, nil
		}
	}
	return nil, fmt.Errorf("resource %q not found in dependencies", shortName)
}

// SetPosition makes the selected position's downstream call. On failure the switch reports
// the unknown position, since the downstream state can no longer be trusted.
func (s *proxySwitch) SetPosition(ctx context.Context, position uint32, _ map[string]any) error {
	if position > uint32(len(s.targets)) {
		return fmt.Errorf("position %d out of range [0, %d]", position, len(s.targets))
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if position == UnknownPosition {
		s.position = UnknownPosition
		return nil
	}

	t := s.targets[position-1]
	if err := t.act(ctx); err != nil {
		s.position = UnknownPosition
		return fmt.Errorf("position %q: %s on %q: %w", t.position.Name, t.position.API, t.position.Resource, err)
	}
	s.position = position
	return nil
}

func (s *proxySwitch) GetPosition(context.Context, map[string]any) (uint32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.position, nil
}

func (s *proxySwitch) GetNumberOfPositions(context.Context, map[string]any) (uint32, []string, error) {
	labels := s.labels()
	return uint32(len(labels)), labels, nil
}

func (s *proxySwitch) labels() []string {
	labels := make([]string, 0, len(s.targets)+1)
	labels = append(labels, UnknownPositionLabel)
	for _, t := range s.targets {
		labels = append(labels, t.position.Name)
	}
	return labels
}

// DoCommand supports {"set_position_by_label": "<name>"}, which selects the position with that
// label (including "unknown") and returns {"position": <index>}.
func (s *proxySwitch) DoCommand(ctx context.Context, cmd map[string]any) (map[string]any, error) {
	raw, ok := cmd["set_position_by_label"]
	if !ok {
		return nil, fmt.Errorf("unsupported command %v", cmd)
	}
	name, ok := raw.(string)
	if !ok {
		return nil, fmt.Errorf("set_position_by_label: expected a string, got %T", raw)
	}
	index := slices.Index(s.labels(), name)
	if index < 0 {
		return nil, fmt.Errorf("set_position_by_label: no position labeled %q", name)
	}
	position := uint32(index)
	if err := s.SetPosition(ctx, position, nil); err != nil {
		return nil, err
	}
	return map[string]any{"position": position}, nil
}
