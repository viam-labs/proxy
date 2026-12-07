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
| `api`      | string | Required  | Call to make. Supported: `DoCommand`.                          |
| `inputs`   | object | Optional  | Arguments for the call. For `DoCommand`, the command map.      |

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
