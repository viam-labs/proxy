# Module proxy

## Model viam:proxy:proxy_switch

A switch whose positions each trigger a call on another resource. Selecting a position makes
that position's call downstream; the switch then reports that position.

Position `0` is always `unknown`. Selecting it makes no call and only records that the real state
is not known. The switch starts at `unknown`, and returns to it whenever a downstream call fails.

### Configuration

```json
{
  "positions": [
    {
      "name": <string>,
      "resource": <string>,
      "api": "DoCommand",
      "inputs": <object>
    }
  ]
}
```

#### Attributes

| Name        | Type  | Inclusion | Description                                                    |
| ----------- | ----- | --------- | -------------------------------------------------------------- |
| `positions` | array | Required  | Ordered positions; the first one is position `1`, and so on.   |

Each position:

| Name       | Type   | Inclusion | Description                                                    |
| ---------- | ------ | --------- | -------------------------------------------------------------- |
| `name`     | string | Required  | Unique label. `unknown` is reserved.                           |
| `resource` | string | Required  | Name of the resource to call. It becomes a dependency.         |
| `api`      | string | Required  | Call to make. Supported: `DoCommand`, `SetGPIO`.               |
| `inputs`   | object | Optional  | Arguments for the call, per `api` below.                       |

`inputs` per `api`:

| `api`       | `resource` must be | `inputs`                                                    |
| ----------- | ------------------ | ----------------------------------------------------------- |
| `DoCommand` | any resource       | The command map, sent as is.                                |
| `SetGPIO`   | a board            | `{ "pin": <string>, "high": <bool> }`, both required. Sets the board pin high or low. |

#### Environment variables in `inputs`

Any `${NAME}` inside a string in `inputs`, at any depth, is replaced by the environment variable
`NAME` of the module process. The bare `$NAME` form is left as is. A referenced variable that is
unset or empty fails validation. viam-server sets `VIAM_MACHINE_FQDN` and `VIAM_MACHINE_ID` for
every module, so one config shared across machines can still send each machine's own identity:

```json
{ "name": "on", "resource": "vacuum", "api": "DoCommand",
  "inputs": { "command": "acquire", "client_id": "${VIAM_MACHINE_FQDN}" } }
```

#### Example Configuration

```json
{
  "positions": [
    { "name": "open",  "resource": "gripper-ctl", "api": "DoCommand", "inputs": { "command": "open" } },
    { "name": "close", "resource": "gripper-ctl", "api": "DoCommand", "inputs": { "command": "close" } }
  ]
}
```

This yields positions `0: unknown`, `1: open`, `2: close`.

A switch over a board pin:

```json
{
  "positions": [
    { "name": "off", "resource": "pi-board", "api": "SetGPIO", "inputs": { "pin": "15", "high": false } },
    { "name": "on",  "resource": "pi-board", "api": "SetGPIO", "inputs": { "pin": "15", "high": true } }
  ]
}
```

### DoCommand

#### `set_position_by_label`

Selects the position with the given label, `unknown` included, exactly as `SetPosition` would with
its index. Returns the selected index.

```json
{ "set_position_by_label": "close" }
```

Response:

```json
{ "position": 2 }
```
