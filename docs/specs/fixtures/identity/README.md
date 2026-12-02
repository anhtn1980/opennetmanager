# Identity reconciliation — golden fixture catalogue

- **Spec:** [SPEC-002](../../SPEC-002-identity-reconciliation.md) (ADR-013)
- **Status:** In review (G1), together with SPEC-002
- **Normative:** yes. The machine-readable fixture files (`SNN-<slug>.yaml`, created by card ID-03) must encode exactly the scenarios below. If a fixture and this catalogue disagree, this catalogue wins until it is amended through a spec change.

All data here is **synthetic**. It contains no customer data, real serial numbers or real topologies.

## 1. Conventions

| Item | Convention |
|---|---|
| MAC shorthand | `m:NN` = `00:00:5e:00:53:NN`, from the RFC 7042 documentation range (globally administered, unicast). The fixture runner must not blocklist this range. |
| Other MACs | `00:50:56:…` = synthetic hypervisor vNIC OUI; `00:00:5e:00:01:xx` = VRRP virtual; `00:00:0c:07:ac:xx` = HSRP v1 virtual; `da:…` = locally administered (randomised). |
| Serials | `SYN-…` (synthetic). Placeholder serials appear only where a scenario tests them. |
| sysObjectID | Under enterprise `32473` (RFC 5612 documentation PEN): `.1.3.6.1.4.1.32473.1.<model>`. |
| IPs | RFC 1918 `10.x` for site LANs; `172.16.x` for DMZ/NAT examples. |
| Sites | `A` (local collector `col-a`), `B` (remote collector `col-b`). |
| Time | `t0` = 2026-01-05T08:00:00Z; offsets such as `t0+15m`. `job` = job_run_id. |
| Weights | K1–K11, groups G1–G5 and T_ATTACH = 80 / T_REVIEW = 40 / MARGIN = 20 from SPEC-002 §3.2–3.5. Each expected score shows its breakdown. |
| Outcomes | `CREATED`, `ATTACHED`, `NEW_WITH_CANDIDATE`, `STUB_UPSERTED`, `ENDPOINT`, `ADDRESS_ONLY`, `IGNORED` (SPEC-002 §4.1). |

### 1.1 Fixture file schema (for ID-03)

```yaml
id: S01
title: Duplicate discovery via two IPs
spec_refs: [§3.5.2, §3.11]
given:                      # identity state before the scenario (devices, endpoints, identifiers, candidates)
  devices: []
  endpoints: []
when:                       # observations, delivered in list order unless `order: any`
  order: listed | any       # any = runner also checks every permutation
  observations:
    - id: O1                # stands for the UUIDv7 observation_id the collector assigns at ingest (C3)
      class: DeviceObservation | NeighborObservation | EndpointSighting | ReachabilityObservation
      party: first | delegated | third   # `operator` is set only by the core (pins, manual promotion)
      site: A
      collector: col-a
      job: j1
      observed_at: t0
      received_at: t0+1s    # defaults to observed_at+1s; observed_at > received_at+5m is clamped and flagged clock_skew, never dropped
      source: snmp | lldp | cdp | arp | fdb | dhcp | icmp | plugin:<id>
      target: 10.0.0.1
      subject: {...}        # delegated only: identifiers of the device described, if it differs from the target (C4)
      identifiers:          # kind names exactly as SPEC-002 §3.2 / C1; K7/K8 fingerprints are derived, never listed
        serial: [SYN-R1]                  # set-valued kinds use lists; component defaults to chassis
                                          # long form: {values: [...], component: chassis|stack_member|module, complete: bool}
        base_mac: m:01
        interface_mac: {values: [m:01, m:02], complete: true}
        snmp_engine_id: "80007ee804:syn-r1"
        sys_object_id: .1.3.6.1.4.1.32473.1.1
        sys_name: r-core-1
        lldp_chassis_id: {subtype: 4, value: m:01}
        mgmt_ip: 10.0.0.1
      attributes: {firmware: 6.5.2}   # optional non-identity attributes (precedence tests)
    - operator: {action: accept|reject|split|undo|promote|demote, ...}   # operator steps interleaved with observations
then:
  decisions: {O1: {outcome: CREATED, device: D1}, ...}
  devices: [...]            # final devices with state, identifiers (status) and site
  endpoints: [...]
  candidates: [...]         # type, pair, status, score
  audit: [...]              # action names that must be present
  events: [...]
  invariants: [no_silent_merge, idempotent_replay]
```

Device labels (`D1`, `S1` for stubs, `E1` for endpoints) are fixture-local names. The runner binds them to the UUIDs it creates.

### 1.2 Invariants checked in every scenario
1. **No silent merge:** no device with first-party observations is merged into another without an `accepted` candidate (or an operator split/undo).
2. **Idempotent replay:** re-delivering any observation in the scenario changes nothing.
3. **Monotonic time:** identifier `last_seen` never decreases; attributes are never overwritten by an older `observed_at`.
4. **Uniqueness:** no active strong identifier (K1–K4) is held by two active devices in the same scope.
5. **Reversibility:** every `identity_operation` in the scenario can be undone back to the pre-operation state (checked in a forked run).

## 2. Scenario index

| Id | Scenario | Key rule exercised | Required by |
|---|---|---|---|
| S01 | Duplicate discovery via two IPs | Strong-ID attach; restricted SNMP view via the interface-MAC set | task brief, ADR-013 |
| S02 | LLDP-only neighbour | Stub upsert, stub → discovered, weak-subtype candidate | task brief |
| S03 | MAC/serial change after RMA | Veto → REPLACE candidate; mainboard swap keeps serial | task brief, ADR-013 |
| S04 | Stacked switches | Set-valued serials, master failover, stub absorption | task brief, ADR-013 |
| S05 | VRRP/HSRP virtual IP | Address flap → shared VIP; FHRP MACs blocked | task brief, ADR-013 |
| S06 | VMs/hypervisors with shared MACs | Ambiguous engine ID, vMotion, duplicate MAC | task brief, ADR-013 |
| S07 | DHCP-renumbered endpoint | Endpoint keyed by MAC; assignment closure; randomised MACs | task brief |
| S08 | NAT/proxy-ARP false match | Proxied sightings; NAT-polled agent identity | task brief |
| S09 | Reused hostname | Name is weak; default names blocked; site scoping | task brief |
| S10 | Controller plugin + SNMP convergence | Delegated party, K2 namespace, re-minted controller ID | SPEC-003 interface |
| S11 | Concurrent race on the same serial | Site-partition serialisation; replay | §3.11 |
| S12 | Late buffered observation (remote collector) | Ordering by `observed_at` | §3.11.3, ADR-012 |
| S13 | Merge candidate → accept → undo | Review workflow, undo, never-again | §3.6–3.7 |
| S14 | Wrong auto-attach → split | Flapping detection, split pins both sides | §3.7.2 |
| S15 | Cross-site relocation | Global IDs never auto-attach across sites | §3.10 |
| S16 | Endpoint → Device promotion | Automatic and manual promotion; demote | §3.9 |
| S17 | Placeholder serials and default names | Validation, weight 0 with reasons | §3.2 |

---

## 3. Scenarios

### S01 — Duplicate discovery via two IPs

Router `r-core-1` at site A has two in-scope addresses. Both are polled in the same job.

```yaml
given: {devices: []}
when:
  order: any
  observations:
    - id: O1   # full SNMPv3 view via 10.0.0.1
      class: DeviceObservation; party: first; site: A; job: j1; observed_at: t0; target: 10.0.0.1
      identifiers:
        serial: [SYN-R1]; base_mac: m:01
        interface_mac: {values: [m:01, m:02, m:03, m:04], complete: true}
        snmp_engine_id: "80007ee804:syn-r1"      # text format (not MAC format)
        sys_object_id: .1.3.6.1.4.1.32473.1.1; sys_name: r-core-1
        lldp_chassis_id: {subtype: 4, value: m:01}; mgmt_ip: 10.0.0.1
    - id: O2   # same router via 10.0.1.1, same data
      ...as O1 except target/mgmt_ip: 10.0.1.1; observed_at: t0+2s
    - id: O3   # variant b: SNMPv2c restricted view via 10.0.1.1 (no ENTITY/BRIDGE/LLDP MIB, no engine ID)
      class: DeviceObservation; party: first; site: A; job: j2; observed_at: t0+1d; target: 10.0.1.1
      identifiers:
        interface_mac: {values: [m:01, m:02, m:03, m:04], complete: true}
        sys_object_id: .1.3.6.1.4.1.32473.1.1; sys_name: r-core-1; mgmt_ip: 10.0.1.1
then:
  decisions:
    O1: {outcome: CREATED, device: D1}       # (or ATTACHED if O2 ran first; final state identical)
    O2: {outcome: ATTACHED, device: D1, score: 255}   # G1 100 + G2 80 (lldp↔lldp) + G3 50 + G4 35 + G5 0 (IP differs)
    O3: {outcome: ATTACHED, device: D1, score: 120}   # G2 70×J(1.0)=70 + G4 35 + G5 15 (10.0.1.1 now held)
  devices:
    - D1: {state: discovered, site: A, serial: [SYN-R1], address_assignments: [10.0.0.1, 10.0.1.1]}
  candidates: []
  notes: O3 is a partial observation → nothing is retired (no serial/base MAC reported).
```

---

### S02 — LLDP-only neighbour

Access point `ap-lobby` is only visible in its neighbours' LLDP tables until SNMP credentials are added.

```yaml
given:
  devices:
    - D1: {sys_name: sw-a, state: discovered, site: A, serial: [SYN-SWA]}
    - D2: {sys_name: sw-b, state: discovered, site: A, serial: [SYN-SWB]}
when:
  order: listed
  observations:
    - id: O1   # sw-a reports neighbour on Gi1/0/5
      class: NeighborObservation; party: third; site: A; job: j1; observed_at: t0; source: lldp
      reporter: D1; local_port: Gi1/0/5
      identifiers: {lldp_chassis_id: {subtype: 4, value: m:20}, sys_name: ap-lobby, mgmt_ip: 10.0.0.50}
    - id: O2   # sw-b also hears it (wireless mesh uplink), same chassis ID
      class: NeighborObservation; party: third; site: A; job: j1; observed_at: t0+5s; source: lldp
      reporter: D2; local_port: Gi1/0/7
      identifiers: {lldp_chassis_id: {subtype: 4, value: m:20}, sys_name: ap-lobby}
    - id: O3   # later: AP polled directly
      class: DeviceObservation; party: first; site: A; job: j2; observed_at: t0+1d; target: 10.0.0.50
      identifiers:
        serial: [SYN-AP1]; base_mac: m:20; lldp_chassis_id: {subtype: 4, value: m:20}
        interface_mac: {values: [m:20, m:21], complete: true}
        sys_object_id: .1.3.6.1.4.1.32473.1.20; sys_name: ap-lobby; mgmt_ip: 10.0.0.50
then:
  decisions:
    O1: {outcome: STUB_UPSERTED, device: S1}        # key (A, subtype 4, m:20); identity_confidence 0.7
    O2: {outcome: STUB_UPSERTED, device: S1}        # same key → same stub, no scoring
    O3: {outcome: ATTACHED, device: S1, score: 105} # G2 80 (lldp mac↔lldp mac) + G4 10 (name vs stub's K8) + G5 15
  devices:
    - S1: {state: discovered, serial: [SYN-AP1], identity_confidence: 1.0}   # the same id is kept, so link evidence survives
  candidates: []
  events: [identity.decision (×3)]
```

**Variant S02b: local chassis-ID subtype (weak).**

```yaml
when:
  - id: O1b  # neighbour reports subtype 7 "ap-lobby-2"
    class: NeighborObservation; party: third; site: A; observed_at: t0
    identifiers: {lldp_chassis_id: {subtype: 7, value: ap-lobby-2}, mgmt_ip: 10.0.0.51}
  - id: O2b  # AP polled; it advertises the same local chassis ID
    class: DeviceObservation; party: first; site: A; observed_at: t0+1d; target: 10.0.0.51
    identifiers: {serial: [SYN-AP2], base_mac: m:22, lldp_chassis_id: {subtype: 7, value: ap-lobby-2},
                  sys_object_id: .1.3.6.1.4.1.32473.1.20, sys_name: ap-lobby-2, mgmt_ip: 10.0.0.51}
then:
  decisions:
    O1b: {outcome: STUB_UPSERTED, device: S2}                 # identity_confidence 0.4
    O2b: {outcome: NEW_WITH_CANDIDATE, device: D3, score_vs_S2: 45}   # G4 max(K9 30, K8 10)=30 + G5 15
  candidates: [{type: MERGE, pair: [S2, D3], status: open, score: 45}]
  notes: No automatic absorption, because the key is not MAC-family or G1 (§3.5.4).
```

---

### S03 — MAC change after RMA

Switch `sw-floor2` fails and is replaced under RMA. The replacement gets the same name, model and IP, but a new serial and new MACs.

```yaml
given:
  devices:
    - D1: {site: A, state: managed, display_name: "Floor 2 access", tags: [floor2],
           serial: [SYN-SW2-A], base_mac: m:30, interface_mac: [m:30, m:31, m:32, m:33],
           sys_object_id: .1.3.6.1.4.1.32473.1.2, sys_name: sw-floor2, mgmt_ip: 10.0.2.10,
           last_first_party_seen: t0-72h}
when:
  - id: O1
    class: DeviceObservation; party: first; site: A; job: j9; observed_at: t0; target: 10.0.2.10
    identifiers: {serial: [SYN-SW2-B], base_mac: m:40, interface_mac: {values: [m:40, m:41, m:42, m:43], complete: true},
                  sys_object_id: .1.3.6.1.4.1.32473.1.2, sys_name: sw-floor2, mgmt_ip: 10.0.2.10}
then:
  decisions:
    O1: {outcome: NEW_WITH_CANDIDATE, device: D2}
        # vs D1: G1 veto (disjoint first-party serials); score 20 (G2 −30, G4 35, G5 15)
        # pre_veto_score 50 (G4 35 + G5 15) ≥ T_REVIEW and D1 unseen for 72h ≥ REPLACE_GRACE (48h)
  candidates: [{type: REPLACE, old: D1, new: D2, status: open, pre_veto_score: 50}]
  operator_actions: [{accept: REPLACE}]
  after_accept:
    D2: {display_name: "Floor 2 access", tags: [floor2], replaces: D1}
    D1: {state: retired, replaced_by_id: D2}
  events: [identity.strong_id_changed {address: 10.0.2.10, previous: D1, observed_serial: SYN-SW2-B}]   # SEC-039, before the decision
  audit: [identity.candidate.opened, identity.candidate.accepted, identity.device.replaced]
```

**Variant S03b: mainboard swap, chassis serial kept.** O1 instead has `serial: [SYN-SW2-A]`, `base_mac: m:44` and `interface_mac: [m:44..m:47]` (complete).
→ `ATTACHED D1`, score 120 (G1 100, G2 −30 because base MACs differ and no MAC matches, G4 35, G5 15). The identifiers `m:30–m:33` become `retired`, and `m:44–m:47` are added. Audit: `identity.identifier.retired` ×5 (base + 4 interface MACs), `identity.identifier.added` ×5.

**Variant S03c: old device still alive.** Same as S03, but D1's `last_first_party_seen` is `t0-1h` (two switches named `sw-floor2`, and the IP was moved).
→ `CREATED D2`, no REPLACE candidate. `identity.strong_id_changed` is raised (10.0.2.10 was not yet shared). 10.0.2.10 is then marked `shared` (`identity.address.shared`), because the device holding it was alive within REPLACE_GRACE.

---

### S04 — Stacked switches

A three-member stack `stk-core` is managed through one IP. Then the master fails.

```yaml
given: {devices: []}
when:
  - id: O1   # full stack poll
    class: DeviceObservation; party: first; site: A; job: j1; observed_at: t0; target: 10.0.3.5
    identifiers:
      serial: {values: [SYN-STK-1, SYN-STK-2, SYN-STK-3], component: stack_member, complete: true}   # members 1(master),2,3 → device_component rows
      base_mac: m:50; lldp_chassis_id: {subtype: 4, value: m:50}
      interface_mac: {values: [m:50, m:51, m:52], complete: true}
      sys_object_id: .1.3.6.1.4.1.32473.1.3; sys_name: stk-core; mgmt_ip: 10.0.3.5
  - id: O2   # t0+1h: member 1 powered off, member 2 becomes master; stack MAC follows the master
    class: DeviceObservation; party: first; site: A; job: j2; observed_at: t0+1h; target: 10.0.3.5
    identifiers:
      serial: {values: [SYN-STK-2, SYN-STK-3], complete: true}
      base_mac: m:51; lldp_chassis_id: {subtype: 4, value: m:51}
      interface_mac: {values: [m:51, m:52], complete: true}
      sys_object_id: .1.3.6.1.4.1.32473.1.3; sys_name: stk-core; mgmt_ip: 10.0.3.5
  - id: O3   # neighbour sw-dist sees the new chassis MAC
    class: NeighborObservation; party: third; site: A; observed_at: t0+1h+5m
    identifiers: {lldp_chassis_id: {subtype: 4, value: m:51}, sys_name: stk-core}
  - id: O4   # variant d: member 2's own management IP, partial (one serial)
    class: DeviceObservation; party: first; site: A; job: j2; observed_at: t0+1h+1m; target: 10.0.3.6
    identifiers: {serial: {values: [SYN-STK-2], complete: false}, base_mac: m:51, sys_name: stk-core,
                  sys_object_id: .1.3.6.1.4.1.32473.1.3, mgmt_ip: 10.0.3.6}
then:
  decisions:
    O1: {outcome: CREATED, device: D1}
    O2: {outcome: ATTACHED, device: D1, score: 220}   # G1 100 (overlap {STK-2,STK-3}); G2 70 (lldp m:51 ↔ ifset m:51 = min(80,70)); no −30 since a MAC matches; G4 35; G5 15
    O3: {outcome: ATTACHED, device: D1, score: 90}    # third-party: G2 80 (lldp↔lldp, m:51 now held) + G4 10
    O4: {outcome: ATTACHED, device: D1, score: 205}   # G1 100 + G2 70 + G4 35; partial → no member marked absent
  devices:
    - D1:
        members: [{serial: SYN-STK-1, present: false}, {serial: SYN-STK-2, role: master, present: true}, {serial: SYN-STK-3, present: true}]
        base_mac: {active: m:51, retired: [m:50]}
        address_assignments: [10.0.3.5, 10.0.3.6]
  candidates: []
  events: [stack.member.absent (after 7 days without SYN-STK-1; not within this scenario)]
```

**Variant S04c: neighbour sees a new stack MAC before the stack is re-polled.** Insert, before O2, a `NeighborObservation` with chassis `m:58` (a stack virtual MAC not yet held). → `STUB_UPSERTED S9`. Then O2' (O2 with `lldp_chassis_id: m:58` and `base_mac: m:58`) → `ATTACHED D1`, followed by automatic **stub absorption**: S9 becomes `merged` into D1 via `identity_operation(op=absorb_stub)`, with audit `identity.device.merged` (actor system) and event `identity.stub.absorbed`. Undoing that operation restores S9.

---

### S05 — VRRP/HSRP virtual IP

Routers `gw-a` and `gw-b` share VIP 10.0.4.1 (VRRP VRID 10). Discovery scope includes the VIP.

```yaml
given:
  devices:
    - R1: {site: A, serial: [SYN-RA], base_mac: m:60, sys_object_id: .1.3.6.1.4.1.32473.1.4, sys_name: gw-a, mgmt_ip: 10.0.4.2, last_first_party_seen: t0-10m}
    - R2: {site: A, serial: [SYN-RB], base_mac: m:61, sys_object_id: .1.3.6.1.4.1.32473.1.4, sys_name: gw-b, mgmt_ip: 10.0.4.3, last_first_party_seen: t0-10m}
when:
  - id: O1   # R1 is master and answers on the VIP
    class: DeviceObservation; party: first; site: A; job: j1; observed_at: t0; target: 10.0.4.1
    identifiers: {serial: [SYN-RA], base_mac: m:60, sys_object_id: .1.3.6.1.4.1.32473.1.4, sys_name: gw-a, mgmt_ip: 10.0.4.1}
  - id: O2   # ARP on core switch
    class: EndpointSighting; party: third; site: A; source: arp; observed_at: t0+1m
    rows: [{ip: 10.0.4.1, mac: "00:00:5e:00:01:0a"}, {ip: 10.0.4.2, mac: m:60}, {ip: 10.0.4.3, mac: m:61}]
  - id: O3   # failover: R2 now master and answers on the VIP
    class: DeviceObservation; party: first; site: A; job: j2; observed_at: t0+2h; target: 10.0.4.1
    identifiers: {serial: [SYN-RB], base_mac: m:61, sys_object_id: .1.3.6.1.4.1.32473.1.4, sys_name: gw-b, mgmt_ip: 10.0.4.1}
then:
  decisions:
    O1: {outcome: ATTACHED, device: R1, score: 205}   # G1 100 + G2 70 + G4 35
    O2: {rows: {10.0.4.1: IGNORED (FHRP virtual MAC → virtual address of VRID 10), 10.0.4.2: attached to R1 interface, 10.0.4.3: attached to R2 interface}}
    O3: {outcome: ATTACHED, device: R2, score: 205}   # R1 is vetoed (serial); R1 pre_veto 15 < T_REVIEW → no candidate
  addresses:
    10.0.4.1: {status: shared, role: virtual, holders: [R1, R2], k10_weight: 0}   # address flap: R1 alive within REPLACE_GRACE
  endpoints: []        # no endpoint for the virtual MAC or for router MACs
  candidates: []
  events:
    - identity.strong_id_changed {address: 10.0.4.1, previous: R1, observed_serial: SYN-RB}   # O3, first flap only (VIP not yet shared)
    - identity.address.shared                                                                # O3, after the decision
  notes: A later failover back to R1 raises no further strong_id_changed, because 10.0.4.1 is now shared.
```

**Variant S05b: HSRP.** As S05, with the virtual MAC `00:00:0c:07:ac:0a`. Same expectations.

**Variant S05c: HA firewall pair with the same hostname.** Both members report `sys_name: fw-cluster` and the same sysObjectID, with serials SYN-FWA and SYN-FWB, both alive and polled via cluster IP 10.0.4.254, whose first-party responder alternates. The second responder: R(FWA) is vetoed, pre_veto 35 + 15 = 50 ≥ T_REVIEW, **but** FWA was seen within REPLACE_GRACE → no REPLACE candidate; `markSharedAddress(10.0.4.254)`. Result: 2 devices, 0 candidates, 10.0.4.254 shared, and one `identity.strong_id_changed` event (first flap only).

---

### S06 — VMs and hypervisors with shared MACs

**S06a: cloned virtual appliances.** Two virtual routers deployed from one template share an SNMP engine ID, have a placeholder serial and a default hostname, and are polled in the same job.

```yaml
when:
  - id: O1
    class: DeviceObservation; party: first; site: A; job: j1; observed_at: t0; target: 10.0.5.11
    identifiers: {serial: [""], snmp_engine_id: "80007ee804:vrouter-tmpl", sys_name: localhost,
                  sys_object_id: .1.3.6.1.4.1.32473.1.9,
                  interface_mac: {values: ["00:50:56:aa:00:01", "00:50:56:aa:00:02"], complete: true}, mgmt_ip: 10.0.5.11}
  - id: O2
    class: DeviceObservation; party: first; site: A; job: j1; observed_at: t0+3s; target: 10.0.5.12
    identifiers: {serial: [""], snmp_engine_id: "80007ee804:vrouter-tmpl", sys_name: localhost,
                  sys_object_id: .1.3.6.1.4.1.32473.1.9,
                  interface_mac: {values: ["00:50:56:aa:00:11", "00:50:56:aa:00:12"], complete: true}, mgmt_ip: 10.0.5.12}
then:
  decisions:
    O1: {outcome: CREATED, device: D1, ignored: {serial: "invalid:placeholder", sys_name: "blocked:default-hostname"}}
    O2: {outcome: CREATED, device: D2}
        # D1 was polled first-party in the same job j1 and disagrees on K5 (disjoint interface MACs)
        # → engine ID marked ambiguous before scoring; remaining score 0
  identifiers_ambiguous: [{kind: snmp_engine_id, value: "80007ee804:vrouter-tmpl", site: A}]
  candidates: []
  audit: [identity.identifier.ambiguous]
```

**S06b: vMotion.** VM endpoint `00:50:56:aa:00:21` is seen in FDB on `sw-a Gi1/0/10` (host-1 uplink) at t0, then on `sw-a Gi1/0/11` (host-2) at t0+15m.
→ one Endpoint E1. Its location changes at t0+15m and the previous location is kept in history. No new endpoint, no candidate.

**S06c: duplicate MAC from a cloned VM whose MAC was not regenerated.** In one FDB snapshot, `00:50:56:aa:00:31` appears on two edge ports (`Gi1/0/12` and `Gi1/0/14`, same VLAN, no LLDP neighbour on either). ARP shows 10.0.5.40 and 10.0.5.41 for that MAC.
→ one Endpoint E2 flagged `duplicate_mac_suspected`, identity_confidence 0.3, event `endpoint.duplicate_mac_suspected`. Both IPs are assigned (2 < PROXY_ARP_MIN_IPS). The MAC is excluded from FDB topology inference.

---

### S07 — DHCP-renumbered endpoint

```yaml
when:
  - {id: O1, class: EndpointSighting, source: arp, site: A, observed_at: t0,         rows: [{ip: 10.0.6.50, mac: m:70}]}
  - {id: O2, class: EndpointSighting, source: arp, site: A, observed_at: t0+15m,     rows: [{ip: 10.0.6.50, mac: m:70}]}
  - {id: O3, class: EndpointSighting, source: arp, site: A, observed_at: t0+1d,      rows: [{ip: 10.0.6.77, mac: m:70}]}
  - {id: O4, class: EndpointSighting, source: arp, site: A, observed_at: t0+1d+1h,   rows: [{ip: 10.0.6.50, mac: m:71}]}
then:
  endpoints:
    - E70: {mac: m:70, first_seen: t0, last_seen: t0+1d,
            assignments: [{ip: 10.0.6.50, from: t0, to: t0+45m (aged: last_seen + 2×15m)}, {ip: 10.0.6.77, from: t0+1d, to: open}]}
    - E71: {mac: m:71, assignments: [{ip: 10.0.6.50, from: t0+1d+1h, to: open}]}
  candidates: []
  notes: E70 and E71 shared an IP over time; they are never merged (endpoints are never auto-merged).
```

**S07c: controller client list.** The same laptop is also reported by plugin `syn-ctrl` as a `ClientSighting` (capability `clients.read`): `{mac: m:70, ip: 10.0.6.77, hostname_hint: lt-0042, attached: {ap: ap-7 (given device at site A), ssid: corp}}`, with `party: third`, at t0+1d+5m.
→ It takes the same fast path as ARP: it refreshes E70's assignment of 10.0.6.77 and sets E70's location to the AP/SSID. No new endpoint, and no effect on any Device.

**S07b: randomised MAC.** Day 1: `{ip: 10.0.6.60, mac: da:00:00:00:00:01, dhcp_hostname: phone-x}`. Day 2: `{ip: 10.0.6.60, mac: da:00:00:00:00:02, dhcp_hostname: phone-x}`.
→ two Endpoints, both `randomised: true` with identity_confidence 0.3. No candidate or correlation. The UI may show the hint "same DHCP hostname".

---

### S08 — NAT/proxy-ARP false match

Firewall `fw-edge` does 1:1 NAT for 10.0.7.100–10.0.7.111 to DMZ servers and answers ARP for those addresses with its inside MAC `m:80`.

```yaml
given:
  devices:
    - FW1: {site: A, serial: [SYN-FW1], interface_mac: [m:80, m:81], own_addresses: [10.0.7.1, 10.0.8.1]}
  endpoints:
    - E82: {site: A, mac: m:82, assignments: [172.16.0.10]}   # SRV-A seen via FW1's DMZ ARP
    - E83: {site: A, mac: m:83, assignments: [172.16.0.11]}   # SRV-B
when:
  - id: O1   # core switch ARP snapshot
    class: EndpointSighting; party: third; site: A; source: arp; observed_at: t0
    rows: [{ip: 10.0.7.1, mac: m:80}, {ip: 10.0.7.100, mac: m:80}, ..., {ip: 10.0.7.111, mac: m:80}]   # 13 rows
  - id: O2   # SNMP poll of NAT address 10.0.7.105, forwarded to SRV-A's agent
    class: DeviceObservation; party: first; site: A; job: j3; observed_at: t0+5m; target: 10.0.7.105
    identifiers: {serial: [SYN-SRVA], interface_mac: {values: [m:82], complete: true},
                  sys_object_id: .1.3.6.1.4.1.32473.1.30, sys_name: srv-a, mgmt_ip: 10.0.7.105}
then:
  decisions:
    O1: {rows: {10.0.7.1: attached to FW1 (own address), 10.0.7.100..111: attached to FW1 as proxied}}
    O2: {outcome: CREATED, device: D-SRVA}    # no device candidate: FW1 does not hold 10.0.7.105 (proxied ≠ assignment)
  endpoints:
    - E82: {state: promoted, promoted_to: D-SRVA}   # automatic promotion by MAC m:82
    - E83: {state: active}
  devices:
    - FW1: {unchanged identifiers, proxied_addresses: [10.0.7.100..111]}
    - D-SRVA: {mgmt_ip: 10.0.7.105 (polled-via), interface_mac: [m:82]}
  new_endpoints: []          # none created for m:80 or for the 12 NAT IPs
  candidates: []
  audit: [endpoint.promoted]
```

**Variant S08b: unmanaged proxy-ARP router.** An ARP snapshot shows 10 IPs → `m:84`, and no device holds `m:84`.
→ one Endpoint E84 (the MAC is real). Its 10 sightings are recorded as `proxied`, no AddressAssignments are opened, and `endpoint.proxy_arp_suspected` is emitted once. The MAC is excluded from FDB inference.

---

### S09 — Reused hostname

```yaml
given:
  devices:
    - D1: {site: A, serial: [SYN-LAB-1], base_mac: m:90, sys_object_id: .1.3.6.1.4.1.32473.1.2,
           sys_name: sw-lab, mgmt_ip: 10.0.9.10, last_first_party_seen: t0-1h}
    - DB: {site: B, serial: [SYN-COREB], sys_name: core-sw, mgmt_ip: 10.0.9.1}
when:
  - id: O1   # a different, newer switch given the same name at site A
    class: DeviceObservation; party: first; site: A; observed_at: t0; target: 10.0.9.20
    identifiers: {serial: [SYN-LAB-9], base_mac: m:91, sys_object_id: .1.3.6.1.4.1.32473.1.7, sys_name: sw-lab, mgmt_ip: 10.0.9.20}
  - id: O2   # site A also has a "core-sw" with the same IP as site B's
    class: DeviceObservation; party: first; site: A; observed_at: t0+1m; target: 10.0.9.1
    identifiers: {serial: [SYN-COREA], base_mac: m:92, sys_name: core-sw, sys_object_id: .1.3.6.1.4.1.32473.1.2, mgmt_ip: 10.0.9.1}
  - id: O3   # two devices with the default hostname "MikroTik" and no serial
    class: DeviceObservation; party: first; site: A; observed_at: t0+2m; target: 10.0.9.30
    identifiers: {sys_name: MikroTik, base_mac: m:93, sys_object_id: .1.3.6.1.4.1.32473.1.8, mgmt_ip: 10.0.9.30}
  - id: O4
    ...as O3 with target/mgmt_ip 10.0.9.31, base_mac: m:94
then:
  decisions:
    O1: {outcome: CREATED, device: D2}   # vs D1: veto; pre_veto 10 (K8 name only — sysObjectID differs) < T_REVIEW
    O2: {outcome: CREATED, device: D3}   # DB is at site B: name and IP are site-scoped → not even a candidate; serials differ
    O3: {outcome: CREATED, device: D4, ignored: {sys_name: "blocked:default-hostname"}}
    O4: {outcome: CREATED, device: D5}
  candidates: []
```

---

### S10 — Controller plugin and SNMP converge on one AP

Plugin `syn-ctrl` (controller instance `ctl-01`) manages AP `ap-7`.

```yaml
when:
  - id: O1   # controller inventory (delegated): call target = controller, subject = the AP (C4)
    class: DeviceObservation; party: delegated; source: plugin:syn-ctrl; site: A; observed_at: t0; target: 10.0.10.2 (controller)
    subject/identifiers: {vendor_api_id: {namespace: syn-ctrl/ctl-01/device_id, value: ap-7f3a},
                  serial: {values: [SYN-AP7], component: chassis}, base_mac: m:a0, sys_name: ap-7, mgmt_ip: 10.0.10.7}
    attributes: {firmware: 6.5.1}
  - id: O2   # direct SNMP poll
    class: DeviceObservation; party: first; source: snmp; site: A; observed_at: t0+10m; target: 10.0.10.7
    identifiers: {serial: [SYN-AP7], base_mac: m:a0, interface_mac: {values: [m:a0, m:a1], complete: true},
                  sys_object_id: .1.3.6.1.4.1.32473.1.20, sys_name: ap-7, mgmt_ip: 10.0.10.7}
    attributes: {firmware: 6.5.2}
  - id: O3   # S10b: AP re-adopted; controller mints a new ID
    class: DeviceObservation; party: delegated; source: plugin:syn-ctrl; site: A; observed_at: t0+2d
    identifiers: {vendor_api_id: {namespace: syn-ctrl/ctl-01/device_id, value: ap-9c21},
                  serial: {values: [SYN-AP7], component: chassis}, base_mac: m:a0, sys_name: ap-7, mgmt_ip: 10.0.10.7}
    attributes: {firmware: 6.5.1}   # stale controller cache, newer observed_at
then:
  decisions:
    O1: {outcome: CREATED, device: D1}
    O2: {outcome: ATTACHED, device: D1, score: 195}   # G1 100 + G2 70 + G4 10 (K8: delegated sys_name has no sysObjectID) + G5 15
    O3: {outcome: ATTACHED, device: D1, score: 195}   # G1: serial matches → K2 conflict does not veto; G2 70; G4 10; G5 15
  devices:
    - D1: {firmware: 6.5.2,             # direct first-party value is not overwritten by newer delegated data (precedence)
           vendor_api_id: {active: ap-9c21, retired: [ap-7f3a]}}
  candidates: []
  order_independence: swapping O1 and O2 gives the same final D1
```

---

### S11 — Concurrent race on the same serial

Two collector workers deliver observations of router `r-edge` (via 10.0.11.1 and 10.0.11.2) within the same millisecond. O1 is then delivered a second time (buffer replay).

```yaml
when:
  order: any
  concurrency: [O1, O2]   # runner submits in parallel goroutines
  observations:
    - {id: O1, class: DeviceObservation, party: first, site: A, job: j5, observed_at: t0, target: 10.0.11.1,
       identifiers: {serial: [SYN-REDGE], base_mac: m:b0, sys_name: r-edge, mgmt_ip: 10.0.11.1}}
    - {id: O2, ..., target: 10.0.11.2, identifiers: {serial: [SYN-REDGE], base_mac: m:b0, sys_name: r-edge, mgmt_ip: 10.0.11.2}}
    - {id: O1, replay: true}
then:
  devices: [D1]                               # exactly one
  decisions: {first_processed: CREATED, second_processed: ATTACHED (score 180 = G1 100 + G2 70 + G4 10), replay: same stored decision}
  identity_decision_rows: 2
  candidates: []
```

---

### S12 — Late buffered observation from a remote collector

Site B's collector was offline from 08:00 to 10:15 and buffered its observations. The device was renamed at 09:45. After reconnecting, the collector delivers a fresh on-demand poll first and the older buffered poll afterwards. The fixture fixes this arrival order:

```yaml
given:
  devices: [D1: {site: B, serial: [SYN-SWB1], sys_name: sw-b-old, last_seen: t0-1d}]
when:
  order: listed
  observations:
    - {id: Onew, class: DeviceObservation, party: first, site: B, collector: col-b,
       observed_at: "10:00", received_at: "10:16",
       identifiers: {serial: [SYN-SWB1], sys_name: sw-b-new, mgmt_ip: 10.1.0.2}}
    - {id: Oold, class: DeviceObservation, party: first, site: B, collector: col-b,
       observed_at: "08:30", received_at: "10:17",    # buffered, delivered after Onew
       identifiers: {serial: [SYN-SWB1], sys_name: sw-b-old, mgmt_ip: 10.1.0.2}}
    - {id: Oold, replay: true, received_at: "10:18"}
then:
  decisions: {Onew: ATTACHED D1, Oold: ATTACHED D1, replay: no-op}
  devices:
    - D1: {sys_name: sw-b-new,                       # not overwritten by the older observation
           identifiers: {sys_name: [{value: sw-b-new, status: active, last_seen: "10:00"},
                                    {value: sw-b-old, status: retired, last_seen: "08:30"}]},
           serial_last_seen: "10:00"}               # greatest(), not the arrival order
  invariants: [monotonic_time]
```

---

### S13 — Merge candidate → accept → undo

Device `edge-1` is first polled with a restricted SNMPv2c credential and later with full SNMPv3 credentials on the same IP.

```yaml
when:
  - id: O1
    class: DeviceObservation; party: first; site: A; job: j1; observed_at: t0; target: 10.0.12.1
    identifiers: {sys_object_id: .1.3.6.1.4.1.32473.1.5, sys_name: edge-1, mgmt_ip: 10.0.12.1}
  - id: O2
    class: DeviceObservation; party: first; site: A; job: j2; observed_at: t0+1d; target: 10.0.12.1
    identifiers: {serial: [SYN-EDGE1], base_mac: m:c0, interface_mac: {values: [m:c0, m:c1], complete: true},
                  sys_object_id: .1.3.6.1.4.1.32473.1.5, sys_name: edge-1, mgmt_ip: 10.0.12.1}
  - operator: {action: accept, candidate: C1, survivor: D1, actor: op-alice, reason: "same box, new creds"}
  - operator: {action: undo, operation: M1, actor: admin-carol, never_again: true}   # undo is Admin-only (proposed default B)
  - id: O3   # next poll, like O2
    ...as O2 with observed_at: t0+2d
then:
  decisions:
    O1: {outcome: CREATED, device: D1}                       # identity_confidence 0.6
    O2: {outcome: NEW_WITH_CANDIDATE, device: D2, score_vs_D1: 50}   # G4 35 + G5 15
    O3: {outcome: ATTACHED, device: D2, score: 220}           # G1 100 + G2 70 + G4 35 + G5 15; D1 scores 50 but do_not_merge(D1, D2) → no candidate
  candidates: [{id: C1, type: MERGE, pair: [D1, D2], status: accepted}]
  operations: [{id: M1, op: merge, survivor: D1, absorbed: D2}, {id: U1, op: undo, reverts: M1}]
  after_undo: {state_equals: state_before_M1, constraints: [do_not_merge(D1, D2)]}
  audit: [identity.candidate.opened, identity.candidate.accepted, identity.device.merged, identity.operation.undone]
  authz: an undo attempted by op-alice (Operator role) → 403; the Operator may accept/reject only.
```

**Variant S13b: blocked undo.** After M1, an Admin splits D1 (operation S1). An attempt to undo M1 → `409` with `blocking: [S1]`. Undo S1 first, then M1 → success.

---

### S14 — Wrong auto-attach → split

Two lab units `lab-x` (10.0.13.1) and `lab-y` (10.0.13.2) run a firmware bug that makes both advertise LLDP chassis MAC `m:d0` and report it as their only interface MAC. They have no serial.

```yaml
when:
  - {id: O1, class: DeviceObservation, party: first, site: A, job: j1, observed_at: t0, target: 10.0.13.1,
     identifiers: {lldp_chassis_id: {subtype: 4, value: m:d0}, interface_mac: {values: [m:d0], complete: true},
                   sys_object_id: .1.3.6.1.4.1.32473.1.6, sys_name: lab-x, mgmt_ip: 10.0.13.1}}
  - {id: O2, ..., observed_at: t0+5s, target: 10.0.13.2, identifiers: {...same MACs..., sys_name: lab-y, mgmt_ip: 10.0.13.2}}
  - (jobs j2, j3 repeat O1 and O2)
  - operator: {action: split, device: D1, move_to_new: [mgmt_ip 10.0.13.2, sys_name lab-y], mark_ambiguous: [m:d0], actor: admin-bob}   # split is Admin-only
  - {id: O7, ...as O2, job: j4}
  - {id: O8, ...as O1, job: j4}
then:
  decisions:
    O1: CREATED D1
    O2: ATTACHED D1 (score 80: G2 lldp↔lldp 80; no disagreement on a ≥50 kind, so no ambiguity)   # the wrong attach
  events: [identity.flapping_suspected (sys_name lab-x↔lab-y ≥3 times in 24h across targets)]
  after_split:
    D1: {pinned: [mgmt_ip 10.0.13.1, sys_name lab-x (via fingerprint)]}
    D3: {pinned: [mgmt_ip 10.0.13.2, sys_name lab-y (via fingerprint)]}
    constraints: [do_not_merge(D1, D3)]
    ambiguous: [m:d0]
  decisions_after:
    O7: ATTACHED D3 (score 160: pinned G4 80 + pinned G5 80; G2 0 because m:d0 is ambiguous)
    O8: ATTACHED D1 (score 160)
  audit: [identity.device.split, identity.identifier.pinned, identity.identifier.ambiguous]
```

---

### S15 — Cross-site relocation

Switch SYN-MV1 is moved from site A to site B.

```yaml
given:
  devices: [D1: {site: A, serial: [SYN-MV1], base_mac: m:e0, sys_name: sw-move, mgmt_ip: 10.0.15.5, last_first_party_seen: t0-3d}]
when:
  - id: O1
    class: DeviceObservation; party: first; site: B; collector: col-b; observed_at: t0; target: 10.1.15.5
    identifiers: {serial: [SYN-MV1], base_mac: m:e0, sys_name: sw-move, mgmt_ip: 10.1.15.5}
  - operator: {action: accept, candidate: C1}
then:
  decisions:
    O1: {outcome: NEW_WITH_CANDIDATE, device: D2 (site B)}   # D1 scores 100 on global G1 only (MAC, name and IP are site-scoped)
  candidates: [{id: C1, type: RELOCATE, keep: D1, other: D2, score: 100, source_site_alive: false}]
  after_accept:
    D1: {site: B, mgmt_ip: 10.1.15.5; site-A-scoped identifiers (m:e0@A, 10.0.15.5@A) retired; m:e0@B active}
    D2: {state: merged, merged_into: D1}
  audit: [identity.device.relocated]
```

**Variant S15b: concurrent cross-site sighting.** A WAN router is reachable from both collectors. Sites A and B observe serial SYN-WAN1 in the same second. The global advisory lock serialises the two observations. The result is exactly one Device per site and **one** RELOCATE candidate with `source_site_alive: true` (warning shown); no attach crosses sites.

---

### S16 — Endpoint → Device promotion

```yaml
given:
  endpoints:
    - E1: {site: A, mac: m:f0, assignments: [10.0.14.20], first_seen: t0-30d}   # printer, seen via ARP for a month
    - E2: {site: A, mac: m:f1, assignments: [10.0.14.21]}
when:
  - id: O1   # S16a: discovery reaches the printer by SNMP
    class: DeviceObservation; party: first; site: A; observed_at: t0; target: 10.0.14.20
    identifiers: {serial: [SYN-PRN1], interface_mac: {values: [m:f0], complete: true}, sys_name: prn-2f,
                  sys_object_id: .1.3.6.1.4.1.32473.1.40, mgmt_ip: 10.0.14.20}
  - operator: {action: promote, endpoint: E2, actor: op-alice}     # S16b: manual promotion
  - id: O2   # later SNMP poll of the manually promoted host
    class: DeviceObservation; party: first; site: A; observed_at: t0+1d; target: 10.0.14.21
    identifiers: {interface_mac: {values: [m:f1], complete: true}, sys_name: cam-07,
                  sys_object_id: .1.3.6.1.4.1.32473.1.41, mgmt_ip: 10.0.14.21}
then:
  decisions:
    O1: {outcome: CREATED, device: D1}    # endpoints are not device candidates
    O2: {outcome: ATTACHED, device: D2, score: 95}   # G2 pinned operator MAC → 80; G5 15
  promotions:
    - {endpoint: E1, device: D1, actor: system}       # automatic, by MAC m:f0
    - {endpoint: E2, device: D2, actor: op-alice}     # D2 created state managed, interface_mac m:f1 pinned (party operator)
  audit: [endpoint.promoted (×2)]
```

**Variant S16c: demote.** An operator promotes endpoint E3 (`m:f2`) by mistake, and an Admin demotes it before any poll (demote is an undo, so it is Admin-only). → E3 is `active` again with its sightings and assignments restored; the created device is `retired`; audit `endpoint.promoted`, `endpoint.demoted`. Demoting E1 (automatically promoted, with first-party evidence for `m:f0`) is **refused** (`409`), because it would be re-promoted at the next poll. The operator uses split instead.

---

### S17 — Placeholder serials and default names

```yaml
when:
  - {id: O1, class: DeviceObservation, party: first, site: A, target: 10.0.16.1,
     identifiers: {serial: ["To be filled by O.E.M."], sys_name: switch, base_mac: m:10, mgmt_ip: 10.0.16.1}}
  - {id: O2, class: DeviceObservation, party: first, site: A, target: 10.0.16.2,
     identifiers: {serial: ["To be filled by O.E.M."], sys_name: switch, base_mac: m:11, mgmt_ip: 10.0.16.2}}
  - {id: O3, class: DeviceObservation, party: first, site: A, target: 10.0.16.3,
     identifiers: {serial: ["0"], base_mac: "00:00:00:00:00:00", interface_mac: {values: ["00:00:0c:07:ac:01", m:12], complete: true}, mgmt_ip: 10.0.16.3}}
then:
  decisions:
    O1: {outcome: CREATED, device: D1, ignored: {serial: "invalid:placeholder", sys_name: "blocked:default-hostname"}}
    O2: {outcome: CREATED, device: D2}          # no shared valid identifier → no candidate
    O3: {outcome: CREATED, device: D3, ignored: {serial: "invalid:placeholder", base_mac: "invalid:all-zero",
                                                 interface_mac["00:00:0c:07:ac:01"]: "blocked:hsrp-virtual"}}
  candidates: []
  breakdown_contains_reasons: true
```

## 4. Coverage matrix (rule → scenario)

| SPEC-002 rule | Scenarios |
|---|---|
| G1 attach / veto / set overlap | S01, S03, S04, S09, S10, S11 |
| G2 MAC family (max, not additive), −30 penalty | S01, S03b, S04, S14 |
| Interface-MAC Jaccard on partial views | S01 (O3), S04 |
| Ambiguity (same-run disagreement / operator) | S06a, S14 |
| Blocklist and validation | S05, S06a, S09, S17 |
| Stub upsert and absorption | S02, S04c |
| REPLACE / RELOCATE / MERGE candidates | S03, S15, S02b, S13 |
| Address flap → shared VIP | S03c, S05 |
| Endpoint fast path, proxy-ARP, randomised MACs, duplicate MACs | S06b, S06c, S07, S08 |
| Promotion / demotion | S08, S16 |
| Idempotency, ordering, concurrency | S11, S12, S15b |
| Merge, split, undo, constraints | S13, S14, S04c |
| Delegated party and attribute precedence | S10 |
| Site scoping | S09, S15 |
| `identity.strong_id_changed` (SEC-039), suppressed on shared addresses | S03, S03c, S05, S05c |
| `ClientSighting` (clients.read) through the endpoint fast path | S07c |
| Role split: Operator accepts or rejects; Admin splits and undoes (proposed default B) | S13, S14, S16c |
