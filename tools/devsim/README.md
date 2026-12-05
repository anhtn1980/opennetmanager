# devsim: SNMP device simulator

Test tool (CARD-M1-11; SPEC-003 §3.16). It serves synthetic fixtures over SNMP v1, v2c and v3 on documentation addresses inside isolated Docker networks. It is never shipped. SSH and HTTP simulation are M4.

## Use
Run from the repository root. Everything except `sim-validate` needs a Docker engine with Linux containers.

| Command | What it does |
|---|---|
| `make sim-validate` | load and check the fixtures; no Docker |
| `make sim-up` | build the image, create the networks, start the simulator |
| `make sim-down` | remove this simulator's container and networks |
| `make sim-smoke` | start a separate instance, check every fixture with net-snmp from a client container, remove it |

Variables: `SIM_NAME` (default `onm-devsim`), `SIM_FIXTURES` (default `tools/devsim/testdata`).

## Networks
| Network | Subnet | Simulator | Fixtures | Docker assigns to clients |
|---|---|---|---|---|
| `<name>-net1` | `192.0.2.0/24` | `.253` | `.1`–`.223` | `.224`–`.252` |
| `<name>-net2` | `198.51.100.0/24` | `.253` | `.1`–`.223` | `.224`–`.252` |
| `<name>-net3` | `203.0.113.0/24` | `.253` | `.1`–`.223` | `.224`–`.252` |

A Docker bridge holds one IPv4 subnet, hence three networks. They are `--internal` (no NAT, no default route) and have no host address on the bridge (`gateway_mode_ipv4=isolated`). That needs Docker Engine 28.0 or later; `sim-up` and `sim-smoke` refuse older engines. No port is published. The subnets are fixed, so only one instance fits on a Docker host at a time. `down` removes only objects labelled `onm.devsim=<name>`; the built image is kept.

## Attaching M2 tests
Run the test in a container on the networks it needs; the host is not meant to reach the simulator.

```sh
docker create --name my-test --network onm-devsim-net1 my-test-image
docker network connect onm-devsim-net2 my-test
docker network connect onm-devsim-net3 my-test
docker start --attach my-test
```

`sim/smoke.go` does exactly this with a statically built Go binary, which is the pattern for Go tests (`go test -c`). Remove your container before `make sim-down`: a network in use cannot be removed.

## Adding a fixture
Create `<dir>/<fixture-id>/` with:

- `fixture.yaml`: see `schemas/simulator-fixture.schema.json` and `testdata/l2-switch/`;
- `snmp/device.snmprec`: one `OID|TAG|VALUE` per line, in ascending OID order. Tags: `2` Integer, `4` String, `4x` String in hex, `5` Null, `6` OID, `64` IpAddress (`64x` hex), `65` Counter32, `66` Gauge32, `67` TimeTicks, `70` Counter64. Numeric values must be numbers and Null must be empty. Opaque (`68`), escaped values (`4e`) and variation modules (`2:module`) are refused;
- the files named under `expected`. Golden observations are M2 work; the baseline files hold `[]`.

Rules the loader enforces:

- `address`: IPv4 in one of the three subnets, last octet 1–223, unique;
- `sanitization.synthetic: true`;
- no `ssh` or `http` endpoint: the schema allows them, but they are refused until their simulation (M4) checks their credentials;
- addresses anywhere in the files: documentation ranges, `0.0.0.0` or network masks; MACs: `00:00:5e:00:53:xx` or locally administered;
- enterprise OIDs: `1.3.6.1.4.1.32473` only;
- communities, user names and passphrases: `[A-Za-z0-9._-]`, containing `test`; passphrases at least 8 characters.

The loader does not check host or domain names (use `example.net`), addresses encoded in OID indexes, or MACs in other notations; the fixture lint of CARD-M1-49 and review cover those.

`sim-smoke` additionally needs, in every fixture, a community, an `auth_priv` user, sysDescr, sysObjectID, sysName and records under IF-MIB `1.3.6.1.2.1.2` and `1.3.6.1.2.1.31`.

## Behaviour to know
- Each fixture is its own SNMP engine (engine ID `80007ed901` + address): its communities and users work on its address only.
- Use SNMPv3 with an empty context name. To allow that, `snmpsim` also answers the **empty community**, and each engine has an internal community `index`: do not rely on either being refused.
- A fixture without a v3 user gets a user with random passphrases, so `snmpsim` does not add its default one.
- `faults` in a descriptor are validated but not simulated yet.
- The simulator log (`docker logs <name>`) records requests and the test credentials.

## Runtime
`snmpsim` in `image/` (OQ-M1-13). Base image, Debian snapshot and Python packages are pinned in `image/Dockerfile` and `image/requirements.txt`. The repository's vulnerability and licence scans do not read these files, and Dependabot does not update them: review them when you change a pin.
