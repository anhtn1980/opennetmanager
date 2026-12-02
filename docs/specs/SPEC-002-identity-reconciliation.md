# SPEC-002: Device identity reconciliation

- **Status:** Approved (G1, owner, 2026-12-02). Open-question recommendations and owner-pending defaults accepted — see [ADR-015](../change-management/adr/ADR-015-m0-5-spec-decisions.md).
- **Author (role):** Architect agent
- **Approver:** Owner/engineer (G1)
- **Related ADRs / PRD sections:** ADR-013 (identity reconciliation, accepted outline), ADR-012 (multi-site, `site_id`/`collector_id` on every observation), ADR-003 (PostgreSQL), ADR-004 (job queue on Postgres), ADR-005 (out-of-process plugins), ADR-007 (contract-first API), ADR-008 (RBAC); Design Review 2026-12 finding F3; PRD §3 (scale tiers), §4 (cadence/retention), §5 (Inventory, Endpoints, Topology); QA-004, QA-006.
- **Milestone:** M0.5 (design, card M0.5-04); implementation M2 (inventory, endpoints, topology).
- **Depends on (in parallel review):** SPEC-001 data model v2, SPEC-003 plugin protocol v0. Every dependency is marked **[A-n]** and listed in §3.12.
- **Golden fixtures:** [fixtures/identity/README.md](fixtures/identity/README.md) (normative scenario catalogue).

---

## 1. Problem and goal

The same physical device reaches OpenNetManager through many paths: several management IPs, LLDP/CDP adverts seen by its neighbours, ARP/FDB/DHCP entries on other devices, and vendor controller APIs exposed by plugins. Without a single reconciliation step the inventory fills with duplicates, topology links attach to phantom nodes, and alerts fire twice. Two opposite errors have to be avoided:

- **False split:** one device shown as two or more (for example one switch per IP).
- **False merge:** two devices shown as one (for example two VRRP routers behind one virtual IP, or cloned VMs). A false merge is worse, because it hides a device and corrupts history. The design therefore prefers a false split plus a review prompt over a silent merge.

**Goal.** A deterministic, auditable reconciler that maps every observation to exactly one Device or Endpoint, explains why, never merges two established devices without an operator, and can undo every identity operation.

**Measurable outcome.**
- All golden scenarios in the fixture catalogue pass, with the exact expected devices, endpoints, candidates and decisions.
- In the tier S reference discovery (300 SNMP devices, several IPs each), duplicate Devices = 0 and false merges = 0.
- Reconciliation adds ≤ 60 s to a tier S full discovery and keeps up with ARP/FDB sightings at tier M (§6).

## 2. Scope

### In scope
- The identifier catalogue: kinds, normalisation, validity rules, scope, weight and pitfalls (§3.2).
- The matching and scoring algorithm with thresholds (§3.4–3.5).
- Merge, replace and relocate candidates, operator review, split and undo, and audit records (§3.6–3.8).
- Endpoint reconciliation and Endpoint→Device promotion (§3.9).
- Per-site scoping under ADR-012 (§3.10).
- Idempotency, ordering and concurrency (§3.11).
- The identity-confidence input to topology (§3.13).
- Performance targets at tier S/M (§6).

### Out of scope
- Physical schema DDL, indexes and partitioning. SPEC-001 owns these; §4 lists the tables and columns this spec needs.
- The plugin wire format. SPEC-003 owns it; §4.3 lists what plugins must emit.
- Topology link inference itself. This spec only supplies identity confidence and change events.
- Virtual contexts, VDOMs and multi-tenant logical devices on one chassis. In v1 one physical chassis (or stack) is one Device.
- Any write to a managed device. Reconciliation is purely internal, and the M0–M5 read-only rule is unaffected.
- Cross-installation identity (federation). Deferred to M5 or later.

## 3. Design

### 3.1 Observation classes

Every collector or plugin output is an immutable `Observation` (ADR-013 §1) that carries `observation_id`, `site_id`, `collector_id`, `job_run_id`, `observed_at` (collector clock), `received_at` (server clock), `source` (`snmp`, `lldp`, `cdp`, `arp`, `fdb`, `dhcp`, `icmp`, `plugin:<id>`), `target` (the address polled, if any) and a list of **identifiers**. The reconciler distinguishes four classes:

| Class | Party | Produced by | Can create | Can change first-party attributes |
|---|---|---|---|---|
| `DeviceObservation` | **first-party**: the device describes itself | SNMP poll of the target; a plugin inventory call for one device | Device | yes |
| `DeviceObservation` (delegated) | **delegated**: an authoritative manager describes a device it manages | Controller plugins (wireless/SD-WAN controllers, cloud managers). Arrives as a plugin `Observation` whose `subject` (the identifiers of the device described, which may differ from the call target) and `party = delegated` are set (SPEC-003) | Device | only attributes not held from a direct first-party observation |
| `NeighborObservation` | **third-party**: device X describes neighbour Y | LLDP/CDP remote tables | stub Device | no |
| `EndpointSighting` | **third-party** | ARP, FDB, DHCP lease and ND tables; controller client lists arriving as plugin `ClientSighting` bodies (capability `clients.read`: mac, ip, hostname hint, attached AP/switch/port/SSID ref) | Endpoint | no |
| `ReachabilityObservation` | none (IP only) | ICMP/TCP sweep | nothing (address sighting only) | no |

Delegated observations count as first-party for scoring, vetoes and ambiguity rules; attribute precedence is direct first-party > delegated > third-party. Third-party data can add evidence and attach to an existing entity, but it can never cause a merge of two first-party Devices and can never overwrite first-party attributes. This limits identifier spoofing: forged LLDP frames from an untrusted port can at worst create or attach to a stub (§5).

### 3.2 Identifier catalogue

Values are normalised before use: MACs become lower-case colon form; serials are trimmed, upper-cased, with internal whitespace collapsed; IPs are canonical text plus `vrf` (default `global`); sysName is lower-cased with the domain suffix stripped only for comparison. An identifier that fails validation is **kept as evidence with weight 0** and reason `invalid:<rule>`, so the UI can explain why it was ignored.

**Canonical wire and storage shape** (shared with SPEC-001 and SPEC-003). An identifier has the fields `kind`, `value`, `namespace` (required for `vendor_api_id`, as `<plugin_id>/<controller_instance_id>/<id_type>`), `subtype` (for `lldp_chassis_id`), `party` (`first|delegated|third|operator`) and `component` (for `serial`: `chassis|stack_member|module`; `module` serials are ignored for identity). The kind names are exactly: `serial`, `vendor_api_id`, `lldp_chassis_id`, `base_mac`, `interface_mac`, `snmp_engine_id`, `sys_object_id`, `sys_name`, `mgmt_ip`, `endpoint_mac`. Catalogue rows K7 (the fingerprint) and K8 (sysName alone) are **computed by the core** from `sys_object_id` + `sys_name`; they are never sent on the wire. K3 and K9 are the same wire kind, `lldp_chassis_id`, split by `subtype`. No strength column is stored: the weights below live in code (`ALGORITHM_VERSION`).

| # | Kind | Source | Scope | Class | Match weight | On conflict | Known pitfalls |
|---|---|---|---|---|---|---|---|
| K1 | `serial` (chassis) | ENTITY-MIB `entPhysicalSerialNum` where `entPhysicalClass = chassis(3)` or `stack(11)`; vendor MIBs; plugin `chassis_serial` | **global** (namespace = vendor) | strong | **100** | **veto** (first-party vs first-party) | Placeholders (`""`, `0`, `N/A`, `None`, `To be filled by O.E.M.`, `123456789`, `SerialNumber`, all-same-character); **module/PSU/SFP serials reported as chassis** (filter by entPhysicalClass and containment root); stacks report one serial **per member** (set-valued, §3.5.3); virtual appliances have no serial or a cloned one; RMA changes it. |
| K2 | `vendor_api_id` | Plugin (controller device ID, cloud device ID, licence/software ID) | **global** (namespace = `<plugin_id>/<controller_instance_id>/<id_type>`) | strong | **100** | **veto** within the same namespace | IDs are only unique inside one controller; re-adoption can mint a new ID; a buggy plugin can repeat IDs (contained by the namespace). Never compared across namespaces. |
| K3 | `lldp_chassis_id` subtype 4 (macAddress) | Own `lldpLocChassisId` (first-party) or neighbour `lldpRemChassisId` (third-party) | site | strong (MAC family) | **80** | see MAC family | Stacks advertise the master's MAC, which changes on master failover; some devices advertise a per-port MAC; FHRP or locally administered MACs (blocklisted). |
| K4 | `base_mac` | BRIDGE-MIB `dot1dBaseBridgeAddress`; vendor system MAC; plugin `base_mac` | site | strong (MAC family) | **70** | MAC family −30 | Equal to the LLDP chassis MAC on most switches (same fact, not additive); all zeros or broadcast on some firmware; cloned in VM templates; changes on stack failover or mainboard RMA. |
| K5 | `interface_mac` (scored as a set) | IF-MIB `ifPhysAddress` (unicast, globally administered, not blocklisted); plugin interface list | site | medium (MAC family) | **70 × J** (Jaccard), only if \|∩\| ≥ 1 and J ≥ 0.3 | none | SVIs, sub-interfaces and bridges share one MAC (set semantics remove repeats); tunnels and loopbacks have none; VRRP/HSRP virtual MACs appear in ifTable on some platforms (blocklisted); hypervisor vNIC MACs can be regenerated; partial SNMP views return a subset. |
| K6 | `snmp_engine_id` | SNMP-FRAMEWORK-MIB `snmpEngineID` / SNMPv3 discovery | site | medium | **50** | −20 | Cloned VM or config images keep the same engine ID; some agents derive it from an IP and change it on renumbering. RFC 3411 format 3 (MAC) is **re-typed into the MAC family** with the embedded MAC as value (weight 70) and is not counted twice. |
| K7 | fingerprint (derived from `sys_object_id` + `sys_name`) | `sysObjectID` + `sysName` (both present, sysName not default) | site | medium | **35** | none | Default hostnames (`switch`, `router`, `mikrotik`, `localhost`, `ubnt`, `openwrt`, `fortigate`, model-number-as-name, …) are blocklisted; hostnames are reused after replacement (fixture S09); renames are normal. sysObjectID alone is only a type hint (weight 0). |
| K8 | `sys_name` (alone, derived when `sys_object_id` is absent or differs) | sysName without sysObjectID; LLDP `SysName` TLV; DHCP hostname | site | weak | **10** | none | As K7, plus DHCP hostnames are user-chosen and often non-unique. |
| K9 | `lldp_chassis_id` other subtypes (1 chassisComponent, 2 interfaceAlias, 3 portComponent, 6 interfaceName, 7 local) and CDP `Device-ID` | First- or third-party | site | weak–medium | **30** | none | Subtype 7 often carries the hostname (same pitfalls as K7); subtype 5 (networkAddress) is **re-typed to K10**; CDP Device-ID can be a hostname, a hostname plus serial, or `SEP<mac>` (re-typed to the MAC family when it matches `SEP[0-9A-F]{12}`). |
| K10 | `mgmt_ip` | The polled target; LLDP management-address TLV; plugin `mgmt_ip` | site + vrf | weak | **15** | none | VRRP/HSRP/CARP virtual IPs, HA cluster IPs, NAT and port forwarding, proxy-ARP, DHCP renumbering, overlapping RFC 1918 space across sites. **Never sufficient alone** (ADR-013 §2), so 15 < T_REVIEW by design. |
| K11 | `endpoint_mac` | ARP/FDB/DHCP/ND sighting | site | endpoint key | n/a (exact key, §3.9) | n/a | Randomised (locally administered) MACs on phones and laptops; proxy-ARP (one MAC, many IPs, fixture S08); VM MAC moves (vMotion); duplicate MACs from cloned VMs. |

**Built-in blocklist (normalisation rule `blocked:<name>`), extendable by operators per site:**
- MAC: all zeros, broadcast, multicast (I/G bit set), VRRP `00:00:5e:00:01:xx` / `00:00:5e:00:02:xx`, HSRP v1 `00:00:0c:07:ac:xx`, HSRP v2 `00:00:0c:9f:fx:xx`, GLBP `00:07:b4:00:xx:xx`, and any locally administered MAC (U/L bit set) **for device identity** (still accepted as `endpoint_mac` with `randomised=true`).
- Serial: the placeholder list above plus values with fewer than 4 characters.
- sysName: the default-hostname list above.

**Ambiguous values.** A (scope, kind, value) is marked `ambiguous` and weighs 0 from then on when either: (a) two Devices that were both observed first-party in the **same job run** present it while they disagree on another identifier of weight ≥ 50 (so they are provably two live devices — fixture S06); or (b) a candidate lookup on it returns more than `MAX_CANDIDATES = 20` devices. Ambiguity is recorded with its evidence, shown to operators, and reversible by an Admin.

### 3.3 Identity state (logical)

- `device_identifier`: (device_id, kind, namespace, value, subtype, scope `global|site`, site_id, party `first|delegated|third|operator`, component (serial only), status `active|retired|ambiguous`, pinned bool, first_seen, last_seen, last_observation_id). A device holds many identifiers, including several values of one kind (stack serials, retired MACs).
- **Uniqueness:** at most one *active* device may hold a given (scope, kind, namespace, value) for strong kinds K1–K4. The reconciler never creates a second holder: if it would, it opens a candidate instead (§3.6). Medium and weak kinds may have several holders.
- `pinned` identifiers are set by an operator (split, accepted merge, manual edit). The reconciler never moves or retires a pinned identifier.
- Device lifecycle states used here **[A-1]**: `stub` (third-party evidence only), `discovered` (first-party seen), `managed`, `retired`, `merged` (an alias pointing to its survivor through `merged_into_id`). A replaced device points to its replacement through `replaced_by_id`.
- `identity_decision`: one row per reconciled observation, holding the outcome, the target entity, a per-kind score breakdown, the thresholds and `algorithm_version`.

### 3.4 Constants

| Constant | Value | Meaning |
|---|---|---|
| `T_ATTACH` | **80** | A score at or above this attaches the observation to the candidate. One strong identifier, a MAC-family match plus the management IP, or a full interface-MAC set plus a fingerprint each reach it. |
| `T_REVIEW` | **40** | A score at or above this (but below `T_ATTACH`) creates a new device **plus** a merge candidate. |
| `MARGIN` | **20** | If the runner-up is within `MARGIN` of the winner and at least `T_REVIEW`, a merge candidate between the two is opened. |
| `MAX_CANDIDATES` | 20 | An identifier value matching more devices than this is too common (it becomes ambiguous). |
| `REPLACE_GRACE` | 2 × the inventory interval (default 48 h) | A vetoed candidate becomes a *replace* candidate only if it has not been seen first-party for this long. |
| `PROXY_ARP_MIN_IPS` | 8 | The number of distinct IPs for one MAC in one ARP table snapshot above which proxy-ARP is suspected. |
| `ALGORITHM_VERSION` | `identity/1` | Stored on every decision. |

The constants live in code with an installation-level config override (not exposed in the UI in v1). Changing them never rewrites past decisions (§3.11.4).

### 3.5 Matching and scoring

#### 3.5.1 Score composition

The score of observation *O* against device *D* is the **sum of group scores**. Inside a group, evidence is **not additive**; the group takes its maximum. This prevents one physical fact (for example a MAC that is both the base MAC and the LLDP chassis ID) from being counted several times.

| Group | Members | Group score | Conflict rule |
|---|---|---|---|
| G1 Hardware/vendor | K1, K2 | max of matched weights (100) | **Veto** if no G1 value matches **and** at least one G1 kind (same namespace) is held first-party on both sides with disjoint values. A matching serial therefore overrides a re-minted controller ID (fixture S10b), and a stack matches on any shared member (S04). |
| G2 MAC family | K3, K4, K5, K6-format-3, K9-`SEP`, LLDP subtype-4 values | max of: for each equal MAC value, `min(w(kind on O), w(kind on D))`; and `70 × J(ifset_O, ifset_D)` | −30 if O and D both have a first-party `base_mac`, they differ, and no MAC in the group matches at all |
| G3 Engine | K6 (non-MAC format) | 50 if equal | −20 if both have one and they differ |
| G4 Naming | K7, K8, K9 (non-MAC) | max of matched weights | none |
| G5 Address | K10 | 15 if equal in the same (site, vrf) | none |

`score = G1 + G2 + G3 + G4 + G5` (penalties included).

`pre_veto_score = G2⁺ + G3⁺ + G4 + G5`: the positive context agreement **without** G1 and without penalties. It is used only for vetoed candidates, to decide whether a REPLACE candidate is warranted (fixture S03: same name, model and IP but a different serial → 35 + 15 = 50).

**Operator-pinned identifiers** (`party=operator`, `pinned=true`) score `max(weight, T_ATTACH)` when matched, because an operator assertion is the strongest evidence available. The UI warns before pinning a K8 or K10 value (VIPs, DHCP).

#### 3.5.2 Pseudocode

```text
func Reconcile(obs) -> Decision:
    if d := decisionStore.get(obs.observation_id): return d             # idempotent replay (§3.11)

    ids := normalise(obs.identifiers)                                 # §3.2: invalid/blocked → weight 0, kept as evidence
    ids := [i for i in ids if not ambiguous(obs.site_id, i)]

    switch obs.class:
        ReachabilityObservation: return recordAddressSighting(obs)    # never creates identity
        EndpointSighting:        return reconcileSightings([obs])     # §3.9 (normally batched)
        NeighborObservation:     return reconcileNeighbor(obs, ids)   # §3.5.4
        DeviceObservation:       return reconcileDevice(obs, ids)

func reconcileDevice(obs, ids) -> Decision:
    lockGlobalKeys(ids where scope == global)                         # §3.11.2; per-site work is already serial
    cands := lookupHolders(obs.site_id, ids)                          # index on (scope, kind, ns, value); resolves `merged` aliases
    cands += lookupHoldersGlobal(ids where scope == global)           # may return devices at other sites
    if |cands| > MAX_CANDIDATES: markAmbiguous(offendingIds); recompute cands

    for D in cands:                                                   # ambiguity rule (a), §3.2
        if D.lastFirstPartyJobRun == obs.job_run_id and disagreesStrongly(obs, D):   # K1–K6, weight ≥ 50, disjoint
            markAmbiguous(sharedMediumIds(obs, D)); drop those ids from ids   # cloned VMs (S06a)

    scored := []
    for D in cands:
        (score, preVeto, veto, breakdown) := score(obs, ids, D)       # §3.5.1
        scored.append({D, score, preVeto, veto, breakdown})

    eligible := sortDesc([s in scored if not s.veto],
                         key = (score, strongestMatchedKindRank, D.created_at asc, D.id asc))
    best, second := eligible[0], eligible[1]                          # either may be nil

    for v in scored where v.veto and holdsActiveAddress(v.D, obs.target) and not isShared(obs.site_id, obs.target):
        raiseSecurityEvent("identity.strong_id_changed", address=obs.target,
                           previous=v.D, observed=strongIds(ids))     # SEC-039, §5; fires before any decision

    if best and best.score >= T_ATTACH:
        if best.D.site_id != obs.site_id:                              # matched only on global ids
            N := createDevice(obs, ids, state=discovered)
            openCandidate(RELOCATE, keep=best.D, other=N, evidence)   # §3.10
            return decide(NEW_WITH_CANDIDATE, N)
        attach(obs, ids, best.D)                                      # §3.5.5
        if second and (second.score >= T_ATTACH
                       or (second.score >= T_REVIEW and best.score - second.score < MARGIN)):
            openCandidate(MERGE, best.D, second.D, evidence)
        absorbMatchingStubs(best.D)                                   # §3.5.4
        return decide(ATTACHED, best.D)

    N := createDevice(obs, ids, state=discovered)
    if best and best.score >= T_REVIEW:
        openCandidate(MERGE, best.D, N, evidence)
    for v in scored where v.veto and v.preVeto >= T_REVIEW:
        if obs.observed_at - lastFirstPartySeen(v.D) >= REPLACE_GRACE:
            openCandidate(REPLACE, old=v.D, new=N, evidence)          # RMA / hardware swap (S03)
        else:
            markSharedAddress(obs.target, v.D, N)                     # both alive: HA pair / same name (S05c)
    absorbMatchingStubs(N)
    return decide(best ? NEW_WITH_CANDIDATE : CREATED, N)
```

`openCandidate(A, B)` is a no-op when a `do_not_merge(A, B)` constraint exists (rejected pair, undo with "never again", or split), unless §3.6.4 allows re-proposal. A device under `do_not_merge` with the attach winner is also skipped as the "second" candidate.

`score()` is a **pure function** of (observation identifiers, device identifiers, constants). It has no I/O, which makes it table-testable against the fixtures.

#### 3.5.3 Set-valued strong identifiers (stacks)

A stack or virtual chassis is **one Device** with one `serial` identifier (`component = stack_member`) per member. Member metadata (`member_index`, `role`, `present`) lives in SPEC-001's `device_component` rows **[A-2]**. G1 matches if the observed serial set and the device serial set **intersect**; it vetoes only if both are non-empty, first-party and **disjoint**. On attach:
- New serials are added (audit `identity.identifier.added`).
- Serials missing from a complete observation (the plugin or MIB reported the full member list) are set to `present=false` and are not deleted. A member that has been absent for 7 days produces a `stack.member.absent` event; the identifier is retired only by the operator or after 30 days.
- A changed stack MAC (master failover) retires the old `base_mac`/LLDP MAC value and adds the new one. The −30 G2 conflict does not prevent attach because G1 already scores 100 (fixture S04).

#### 3.5.4 Neighbour observations and stubs

`reconcileNeighbor` handles an LLDP/CDP remote-table entry reported by device X about neighbour Y:
1. Score Y's identifiers against first-party devices exactly as in §3.5.2. If the score is ≥ T_ATTACH, attach the **third-party** evidence (add `party=third` identifiers that are not already held; never overwrite attributes). Record the link evidence for topology.
2. Otherwise **upsert a stub** keyed exactly by (site, chassis-ID subtype, chassis-ID value). Stub creation is idempotent: several neighbours reporting the same chassis ID reach the same stub, with no scoring.
3. Never open MERGE candidates from third-party data alone.

**Stub absorption (`absorbMatchingStubs`)**: after a first-party attach or create, any stub at the same site whose key equals an active identifier of the device in the MAC family or G1 is absorbed automatically: the stub becomes a `merged` alias of the device, its link evidence is re-pointed, and an audited, undoable `identity_operation(op=absorb_stub)` is written. This is not a "silent merge" under ADR-013 §3: a stub has no first-party identity, and absorption requires an exact strong or MAC match with no conflict. A stub that matches only weakly (subtype 7 hostname) gets a MERGE candidate instead (fixture S02 variant b).

#### 3.5.5 Attach

`attach(obs, ids, D)`, in one transaction:
- Upserts every non-blocked identifier: `last_seen = greatest(last_seen, obs.observed_at)`, `first_seen = least(...)`. An observed value that is **older** than D's current value of the same single-valued kind is stored as `retired` history (fixture S12).
- Values D holds in a kind that this observation reports **completely** (the source marks the kind `complete`, as a full ifTable walk or a full stack member list does) but no longer contains are **retired**, not deleted, and only if their `last_seen ≤ obs.observed_at`. Pinned identifiers are never retired. Partial observations (a single member's serial, a restricted SNMP view) retire nothing.
- Updates first-party attributes (sysName, model, firmware, …) only if `obs.observed_at` is newer than the attribute's `observed_at` (last-writer-wins by observation time, §3.11.3).
- Opens or refreshes the AddressAssignment for `obs.target` on the matching interface **[A-3]**.
- **Address flap:** if `obs.target` is an open assignment of another device that was seen first-party within REPLACE_GRACE, the address is marked `shared` (role `virtual`) on both devices and its K10 weight becomes 0 at that site. This covers VRRP/HSRP VIPs and HA cluster IPs (fixture S05). Emits `identity.address.shared`.
- **Identity flapping:** if a first-party single-valued attribute (sysName, model) of D alternates between values ≥ 3 times within 24 h across different targets, emit `identity.flapping_suspected` so an operator can review and split (fixture S14).
- Sets `state = discovered` if D was a `stub`.

### 3.6 Candidates and operator review

#### 3.6.1 Candidate types

| Type | Meaning | Created when | Accept does |
|---|---|---|---|
| `MERGE` | A and B are probably the same device | Score in [T_REVIEW, T_ATTACH); two devices ≥ T_ATTACH for one observation; or a close runner-up | Merge B into A (§3.7.1) |
| `REPLACE` | New device N replaces retired hardware O (RMA) | Strong-ID veto, pre-veto score ≥ T_REVIEW, O not seen first-party for ≥ REPLACE_GRACE | N inherits O's operator-owned attributes (display name, location, tags, notes, alert-rule bindings, config-backup lineage link); O → `retired` with `replaced_by_id = N`. Metric histories stay separate but linked. |
| `RELOCATE` | A device moved to another site | Global strong ID matches a device at another site | Merge the provisional device N at the new site into the original device; the device's `site_id` becomes the new site; site-scoped identifiers at the old site are retired |

A candidate stores both device IDs, the type, the score, the full breakdown, the triggering observation IDs, `status` (`open|accepted|rejected|expired|superseded`), and its creator, decider and timestamps. Only one open candidate may exist per unordered device pair and type. New evidence updates the existing candidate's score and evidence and does not open a second one.

#### 3.6.2 Lifecycle
- `open` → `accepted` (operator) → operation applied.
- `open` → `rejected` (operator) → a `do_not_merge(A, B)` constraint is recorded.
- `open` → `superseded`: one side was merged elsewhere or retired.
- `open` → `expired`: neither side has been seen for 30 days.
- REPLACE → `superseded` automatically if O is seen first-party again (it was not dead).

#### 3.6.3 Review UI (requirements for the OpenAPI/UI cards)
- A queue per site, sorted by score, with a side-by-side diff of identifiers, highlighting which kinds matched, conflicted or were blocked, and why.
- Actions: **Accept** (choose survivor; default = older device), **Reject** (optionally "never propose this pair"), **Defer**.
- A badge count of open candidates on the inventory and topology views; devices with an open candidate carry `identity_pending=true`.

#### 3.6.4 Rejected pairs
A rejected pair is not proposed again unless new evidence raises its score by ≥ MARGIN **or** adds a matching G1 identifier. A rejected pair whose only shared identifier is a now-ambiguous value is never re-proposed.

### 3.7 Merge, split and undo

All operations are **logical and reversible**. No observation, identifier or history row is deleted.

#### 3.7.1 Merge (B into survivor A)
1. Lock both device rows (ascending id order).
2. Re-point B's identifiers, interfaces (matched by normalised interface key; on a conflict the newer first-party observation wins and the loser is kept as `retired`), address assignments, topology link endpoints, open events/alerts, and config-snapshot lineage to A.
3. B → `state=merged`, `merged_into_id=A`. API reads of B return `301`-style redirect metadata to A **[A-4]**.
4. Values that conflicted (for example two serials) become `pinned` identifiers of A, so the veto no longer separates them.
5. Write `identity_operation(op=merge)` with the full **row-level delta** (every moved row ID with its previous foreign key and any overwritten attribute value) and emit `identity.device.merged`.

#### 3.7.2 Split
An operator selects identifiers (and optionally interfaces) on device A to move to a new device C. The selected identifiers are **pinned** to C, and the remaining active site-scoped identifiers of A are pinned to A (the operator can untick them). A shared value that caused the wrong attach can be marked ambiguous in the same action. Pinning both sides keeps later observations of either device attaching to the right one. Observations whose decisive identifiers moved are re-attributed in the read model (their `identity_decision` rows are kept; a `reattributed_by` link records the split). A `do_not_merge(A, C)` constraint is recorded. Emits `identity.device.split`. Fixture S14.

#### 3.7.3 Undo
`identity_operation` rows form a per-device log. Undo applies the stored inverse delta. It is allowed only if no later operation touched the same rows (checked with row version counters). Otherwise the API returns `409` listing the blocking operations, which must be undone first (LIFO). Undo of a merge restores B; an optional "don't propose again" records `do_not_merge`. Undo is itself an operation (`op=undo`, `reverts=<id>`) and is auditable. Fixture S13.

### 3.8 Audit records

| Action (`AuditRecord.action`) | Actor | Target | Payload |
|---|---|---|---|
| `identity.decision` (high volume, stored in `identity_decision`, not AuditRecord) | system | observation → entity | outcome, scores, algorithm_version |
| `identity.candidate.opened` / `.updated` / `.expired` / `.superseded` | system | candidate | type, devices, score |
| `identity.candidate.accepted` / `.rejected` | user | candidate | survivor, reason text |
| `identity.device.merged` / `.split` / `.replaced` / `.relocated` | user (or system for `absorb_stub`) | devices | operation id |
| `identity.operation.undone` | user | operation | reverted op id |
| `identity.identifier.added` / `.retired` | system | identifier | observation id, old/new value |
| `identity.identifier.ambiguous` / `.unambiguous` | system / Admin | identifier | evidence |
| `identity.address.shared` / `identity.flapping_suspected` | system | address / device | evidence |
| `identity.identifier.pinned` / `.edited` / `.blocklisted` | user | identifier | before/after |
| `endpoint.promoted` / `.demoted` | system or user | endpoint, device | trigger |

Every record carries `correlation_id` (job run or API request), `site_id` and the actor. Retention: AuditRecord ≥ 1 year (PRD §4); `identity_decision` **90 days**, partitioned monthly (high volume; the durable record of each identity change is the operation and audit trail); `identity_operation` **13 months** (aligned with inventory change history). Undo is offered only while the operation row exists.

### 3.9 Endpoints and promotion

**Endpoint key:** (site_id, `endpoint_mac`) (ADR-013 §4). Endpoints are reconciled by a **set-based fast path**, not per-row scoring, because sightings are high volume (PRD §4: every 15 min):

```text
func reconcileSightings(batch):                     # one site, one collection snapshot per source device
    rows := normalise(batch)
    for r in rows:
        if r.mac invalid | multicast | FHRP-virtual:
            if FHRP-virtual: recordVirtualAddress(r)  # VIP ↔ FHRP group on the owning routers (S05)
            continue
        if dev := interfaceMacOwner(site, r.mac):     # MAC belongs to a known Device interface
            attachSightingToDevice(dev, r)            # not an endpoint
            if r.ip not in dev.ownAddresses: flag r as `proxied`   # NAT/proxy-ARP (S08)
            continue
    proxySuspects := {(src, mac) : |distinct ip in snapshot(src) for mac| >= PROXY_ARP_MIN_IPS}
    upsert endpoints ON CONFLICT (site_id, mac) DO UPDATE last_seen = greatest(...)
        set randomised = U/L bit; oui_vendor = lookup(mac)
    for each (endpoint, ip) not proxied and mac not in proxySuspects:
        open/refresh AddressAssignment(endpoint, ip, observed_at)
        close any other endpoint's open assignment of the same (site, vrf, ip) at observed_at   # IP moved (S07)
    age out: close assignments not refreshed for 2 × sighting interval
    for (endpoint, mac) in proxySuspects: record sightings as `proxied`; emit `endpoint.proxy_arp_suspected` once
    location: FDB (switch, port, vlan) → latest by observed_at; the same MAC on two access ports in one snapshot → `duplicate_mac_suspected` (S06c)
```

Rules:
- IP-only data (ReachabilityObservation) never creates an Endpoint. It is stored as an address sighting and linked once a MAC is known.
- Randomised MACs create an Endpoint flagged `randomised=true` with identity confidence 0.3. They are **never** correlated with another endpoint automatically (privacy and false-merge risk). DHCP client-id and hostname are shown as hints only (fixture S07b).
- Endpoints are never merged with each other automatically.

**Promotion (Endpoint → Device):**
- **Automatic:** after a first-party Device decision commits, every active Endpoint at the same site whose MAC equals one of the device's MAC-family identifiers is promoted: `endpoint.state=promoted`, `promoted_to=device_id`. Its sighting history stays readable through the device, and assignments move to the matching interface. Audited (`endpoint.promoted`, actor=system) and undoable. This is attachment of third-party evidence to a first-party identity, not a device merge.
- **Manual:** an operator promotes an endpoint (for example a printer to monitor). A Device is created in state `managed` with the endpoint MAC as an `interface_mac` identifier (`party=operator`, `pinned`). A later SNMP poll then scores G2 = max(70 × J, T_ATTACH for a pinned value) = 80 + G5 = 15 = 95 ≥ T_ATTACH and attaches (fixture S16b).
- **Demote** (undo of promotion) restores the endpoint and moves sightings back. It is refused (`409`) while first-party evidence still holds the endpoint's MAC, because the endpoint would be re-promoted at the next poll. Use split instead (fixture S16c).
- Retired identifiers never score. They are kept only as history.

### 3.10 Per-site scoping (ADR-012)

- Every observation carries `site_id` and `collector_id`. A collector may only emit observations for its own enrolled site (enforced at ingest **[A-5]**).
- **Site-scoped kinds** (K3–K11) match only within the same site, because RFC 1918 addresses, hostnames and even MACs on isolated L2 domains legitimately repeat across sites.
- **Global kinds** (K1, K2) match across sites but **never auto-attach across sites**: a cross-site match creates a device at the observing site plus a `RELOCATE` candidate (fixture S15). This catches genuinely moved devices without letting one site's collector rewrite another site's inventory.
- Reconciliation is serialised per site by a per-site advisory lock (§3.11). Global-key locks serialise the rare cross-site cases.
- Within a site, `mgmt_ip` and endpoint IP assignments are additionally scoped by `vrf` (modelled in SPEC-001 **[A-6]**). The default VRF value is `'global'`.

### 3.11 Idempotency, ordering and concurrency

#### 3.11.1 Idempotent ingest
On the wire a plugin sends one Observation per record. Ingest groups them per (call, subject device, body type) into **one** `observation` row with a canonical array payload; metrics go only to the MetricStore and never reach the reconciler. Each `observation` row gets a UUIDv7 `observation_id` assigned by the **collector process** (built-in or remote) at ingest, before any buffering, so a replay from a remote collector's buffer carries the same ID. The row is unique on (collector_id, observation_id), and re-delivery is `ON CONFLICT DO NOTHING`. `identity_decision` has primary key `observation_id`, so replaying reconciliation returns the stored decision.

#### 3.11.2 Concurrency model
- **Ingest is concurrent; reconciliation is serial per site.** Ingest inserts `observation` rows with `status = 'pending'`. A reconciler worker drains a site's pending rows in batches while it holds the **per-site advisory lock** `pg_advisory_xact_lock(hashtextextended('identity-site|<site_id>', 0))`. It selects `WHERE site_id = $1 AND status = 'pending' ORDER BY received_at, observation_id`, and each processed row becomes `status = 'reconciled'` in the same transaction as its decision. Workers for different sites run in parallel. A worker is woken by `NOTIFY` on ingest, with a periodic sweep as a fallback. **No job_run is enqueued per observation.** Only one worker holds a site at a time, so per-site decisions are deterministic and two observations sharing a serial cannot race (fixture S11).
- Global-scope identifiers (K1, K2) are additionally locked with `pg_advisory_xact_lock(hashtextextended('<kind>|<ns>|<value>', 0))`, taken in ascending key order to avoid deadlocks, because two sites can see the same serial at once (fixture S15).
- Operator operations (merge, split, undo, accept) take the same per-site advisory lock, so they never interleave with automatic decisions for that site.
- Each decision, together with its identifier upserts, candidates and audit, commits in **one transaction**. A crash before commit leaves the observation unreconciled and it is retried.

#### 3.11.3 Ordering
- Within a site, pending observations are drained in `received_at` order (ties broken by `observation_id`). Decisions therefore depend on arrival order only when two observations disagree on identity, and that is exactly when a candidate is opened for a human.
- **Time-based fields always use `observed_at`, never arrival.** Identifier `first_seen`/`last_seen` are monotonic (`least`/`greatest`). Attributes are last-writer-wins by `observed_at`. Assignments open and close at `observed_at`. A late, buffered observation (remote collector offline) can add evidence but cannot overwrite newer state (fixture S12).
- The REPLACE_GRACE check uses `observed_at`.
- Clock skew: if `observed_at > received_at + 5 min`, `observed_at` is clamped to `received_at` and the row is flagged `clock_skew`. An observation is **never dropped** for skew alone.

#### 3.11.4 Determinism and re-scoring
`score()` is pure. With the same identity state and observation, the reconciler gives the same decision. Changing constants or `ALGORITHM_VERSION` never rewrites past decisions. An Admin-triggered **re-score job** evaluates current device pairs under the new rules and can only *open candidates*; it never merges.

### 3.12 Assumptions on parallel specs

| Id | Assumption | Owner spec | If wrong |
|---|---|---|---|
Status after the cross-review of SPEC-001…004 (canonical decisions C1–C16):

| Id | Assumption | Owner spec | Status |
|---|---|---|---|
| A-1 | Device lifecycle includes `stub`, `discovered`, `managed`, `retired`, `merged`, with `merged_into_id` and `replaced_by_id`. | SPEC-001 | **Resolved** (C2): SPEC-001 adds `stub`, `merged` and `replaced_by_id`. |
| A-2 | A stack or virtual chassis is one Device; members (index, role, serial, present) are child rows. | SPEC-001 | **Resolved**: members are `device_component` rows; member serials are `serial` identifiers with `component = stack_member`. |
| A-3 | AddressAssignment links an IP to an Interface **or** an Endpoint, with `valid_from`/`valid_to` and provenance (QA-004). | SPEC-001 | **Resolved** (C16): `address_assignment` has nullable `interface_id` and `endpoint_id`, with a CHECK that exactly one is set. |
| A-4 | The API exposes merged devices as redirects to the survivor. | OpenAPI v0 (M0.5-07) | Open: to be settled in OpenAPI v0. |
| A-5 | Observations are authenticated per collector, and `site_id` is bound to the collector's enrolment. | SPEC-004 / ADR-012 | Open, expected in SPEC-004. If it is wrong, the spoofing analysis in §5 is weaker. |
| A-6 | VRF is modelled on addresses. | SPEC-001 | **Resolved** (C13): VRF is modelled; the default value is `'global'`. |
| A-7 | Plugins emit typed identifiers in the canonical shape (§3.2, §4.3), with `subject` and `party`, and do not decide identity. | SPEC-003 | **Resolved** (C1, C4). |
| A-8 | Observation and endpoint-sighting tables are time-partitioned, with 90-day sighting retention (PRD §4). | SPEC-001 | **Resolved**: sightings are kept 90 days. Observation granularity and IDs follow C3 (§3.11.1). |

### 3.13 Interaction with topology confidence (QA-006)

- Each Device and Endpoint exposes `identity_confidence` ∈ [0, 1], recomputed on every decision:

| Basis | identity_confidence |
|---|---|
| First-party, holds an active G1 identifier | 1.0 |
| First-party, MAC family only | 0.9 |
| First-party, naming/address only | 0.6 |
| Stub keyed by an LLDP MAC chassis ID / CDP `SEP` MAC | 0.7 |
| Stub keyed by another chassis-ID subtype or a CDP hostname | 0.4 |
| Endpoint (globally administered MAC) | 0.8 |
| Endpoint (randomised MAC, or `duplicate_mac_suspected`) | 0.3 |
| Any device with an open MERGE/REPLACE candidate | the value above × 0.8, and `identity_pending=true` |

- **Link confidence** (owned by the topology module) must be `≤ min(evidence_confidence, identity_confidence(a), identity_confidence(b))`. The topology module may compute it more strictly but never higher.
- FDB-based inference **excludes** MACs flagged `proxied`, `ambiguous`, `duplicate_mac_suspected` or FHRP-virtual, and treats randomised MACs as endpoint-only evidence.
- Topology **does not infer across an open candidate**: two nodes with an open MERGE candidate are drawn separately with a "possible duplicate" marker, and links are not deduplicated between them until the candidate is resolved.
- Identity events (`identity.device.merged|split|replaced|relocated`, `identity.stub.absorbed`, `endpoint.promoted|demoted`, `identity.operation.undone`) are published on the internal event bus. The topology module recomputes links touching the affected entities. On merge, duplicate links between the same interface pair collapse into one, keeping the union of evidence; undo restores them.
- LLDP-only neighbours appear on the map as stub nodes, with their identity confidence shown, rather than being dropped.

## 4. Contracts

These are **logical** contracts. The exact DDL comes from SPEC-001, and the OpenAPI from M0.5-07.

### 4.1 Tables (canonical, C2; DDL in SPEC-001)
- `observation` (owned by SPEC-001): one row per (call, subject device, body type) (C3), with `status` including `pending` → `reconciled` (C9). The reconciler reads only rows with `status = 'pending'`.
- `device`: lifecycle includes `stub` and `merged`; columns `merged_into_id` and `replaced_by_id`.
- `device_identifier` (§3.3). There is no strength column; weights live in code. Unique partial index on `(scope_key, kind, namespace, value) WHERE status='active' AND kind IN (K1..K4)`, where `scope_key = 'global'` or `site_id`. B-tree index on `(site_id, kind, value)` for lookups.
- `identity_decision` (PK `observation_id`; `site_id`, `outcome` enum `ATTACHED|CREATED|NEW_WITH_CANDIDATE|STUB_UPSERTED|ENDPOINT|ADDRESS_ONLY|IGNORED`, `entity_type`, `entity_id`, `breakdown jsonb`, `algorithm_version`, `decided_at`). Time-partitioned monthly, 90-day retention (C15).
- `identity_candidate` (§3.6.1). Unique partial index on `(least(a,b), greatest(a,b), type) WHERE status='open'`.
- `identity_operation` (`id`, `op` enum `merge|split|replace|relocate|absorb_stub|promote|demote|undo`, `devices uuid[]`, `delta jsonb`, `reverts uuid null`, `actor`, `created_at`). 13-month retention (C15).
- `identity_constraint` (`kind = do_not_merge`, `a`, `b`, `created_by`, `reason`).
- `identifier_blocklist` (`site_id null`, `kind`, `pattern`, `source builtin|operator`).
- `identifier_ambiguity` (`scope_key`, `kind`, `value`, `evidence jsonb`, `since`, `cleared_by`).

### 4.2 API (proposed for OpenAPI v0, M0.5-07)
- `GET /api/v1/sites/{siteId}/identity/candidates?status=open`
- `POST /api/v1/identity/candidates/{id}:accept` (body: `survivor_id`, `reason`)
- `POST /api/v1/identity/candidates/{id}:reject` (body: `never_again`, `reason`)
- `GET /api/v1/devices/{id}/identity`: identifiers, decision history, operations
- `POST /api/v1/devices/{id}:split` (body: identifier IDs, interface IDs)
- `POST /api/v1/identity/operations/{id}:undo`
- `POST /api/v1/endpoints/{id}:promote` and `POST /api/v1/devices/{id}:demote`
- `PATCH /api/v1/identity/identifiers/{id}` (pin/unpin, mark ambiguous or clear; Admin)
- SSE events: `identity.candidate.opened`, `identity.device.merged`, … (ADR-007)

### 4.3 Plugin and collector output (canonical, C1/C4/C5; proto in SPEC-003)
- **Identifier:** `Identifier { kind, value, namespace?, subtype?, party, component? }`, with the exact kind names from §3.2: `serial`, `vendor_api_id`, `lldp_chassis_id`, `base_mac`, `interface_mac`, `snmp_engine_id`, `sys_object_id`, `sys_name`, `mgmt_ip`, `endpoint_mac`. `namespace` is required for `vendor_api_id` (`<plugin_id>/<controller_instance_id>/<id_type>`). `subtype` is required for `lldp_chassis_id`. `component ∈ {chassis, stack_member, module}` is required for `serial`, and `module` serials are ignored for identity. A plugin may mark a kind `complete` when it reports the full set (§3.5.5).
- **Party:** `party ∈ {first, delegated, third}` on the wire (`operator` is set only by the core). A plugin polling a device itself sends `first`. A controller describing a device it manages sends `delegated` and puts that device's identifiers in `Observation.subject`, which may differ from the call target. A controller's client list is `third`.
- **Clients:** client lists arrive as `ClientSighting` bodies (mac, ip, hostname hint, attached AP/switch/port/SSID ref) under capability `clients.read`. They feed the endpoint fast path (§3.9) exactly like ARP/FDB sightings.
- **Capabilities used by identity:** `inventory.read`, `interfaces.read`, `neighbors.read`, `fdb.read`, `arp.read`, `clients.read`. There are no write capabilities before M6.
- **Built-in SNMP** (built in for M2–M3; plugins arrive in M4, C6 accepted in ADR-015) emits the same `Identifier` shape. The reconciler does not care whether a plugin or the built-in collector produced an observation.
- Plugins **must not** decide identity or send core device IDs. `observation_id` is assigned by the collector process, not the plugin (§3.11.1).

> Note: K2 from a controller counts as G1 evidence because the controller is authoritative for its own IDs. Delegated data never overwrites attributes held from a direct first-party poll (fixture S10).

## 5. Security and safety

- **Read-only guarantee:** reconciliation reads stored observations and writes only OpenNetManager's own database. It sends nothing to managed devices.
- **Authorization (ADR-008). Proposed default, accepted by owner 2026-12-02, ADR-015:** `identity.review` (accept or reject candidates; manual promote) for the Operator and Admin roles. `identity.admin` for Admin only: split, undo (including demote), pin/unpin, ambiguity changes, blocklist, the re-score job and the constants override. Viewer gets read-only access to identity data.
- **Strong-identifier change on a known address (SEC-039, C14):** when an observation polled via an address that is an active `mgmt_ip` of device D returns a strong identifier (K1/K2) that **vetoes** D, the reconciler raises the security event `identity.strong_id_changed` with the address, D and the new strong IDs. It fires before any decision. It is not raised for addresses already marked `shared` (VRRP/HA VIPs, §3.5.5), so a VIP alerts once, on its first flap. Legitimate causes include RMA, IP reuse and VIP failover; malicious causes include an impostor device taking over a management IP. Fixtures S03, S03c, S05 and S05c.
- **Spoofing:** an attacker on an access port can send forged LLDP/CDP or ARP. Mitigations: third-party data never overwrites first-party attributes and never triggers device merges; stub absorption requires an exact MAC/strong-ID match **with a first-party device**; MAC family conflict penalties apply; a spoofed chassis ID that collides with a first-party device's MAC only attaches link evidence (it is flagged for topology through identity confidence and multi-port detection). This is reported to the threat model (SPEC-004) as threat "identity poisoning via L2 adverts".
- **Plugin isolation:** K2 namespaces stop one plugin from claiming another plugin's or controller's devices.
- **Audit:** §3.8. Every operator identity action is in AuditRecord with actor and reason.
- **Privacy:** endpoint MACs and DHCP hostnames are personal data in some jurisdictions. Retention follows PRD §4 (90 days for sightings). Randomised MACs are not correlated.
- **Resource safety:** `MAX_CANDIDATES` and per-site serialisation bound the work done for one observation. A malicious flood of distinct MACs is bounded by the sighting ingest rate limits (SPEC-004).

## 6. Non-functional requirements

| Metric | Tier S target | Tier M target |
|---|---|---|
| Device observation reconcile latency (p95, warm cache) | ≤ 30 ms | ≤ 50 ms |
| Reconcile overhead on a full discovery (≈ 300 / 1,000 devices × up to 3 IPs) | ≤ 60 s total | ≤ 3 min total |
| Endpoint sighting throughput (fast path, set-based) | ≥ 5,000 rows/s | ≥ 5,000 rows/s; a 15-min cycle of ≤ 100k rows finishes in ≤ 60 s |
| Candidate lookups per observation | O(#identifiers) index probes, ≤ MAX_CANDIDATES devices scored | same |
| Memory for the optional identifier cache | ≤ 50 MB (≈ 300 dev × 100 ids + 3k endpoints) | ≤ 150 MB |

- Sizing: at tier M, ≈ 1,000 devices × ~60 identifiers (mostly interface MACs) ≈ 60k `device_identifier` rows plus 10k endpoints. This fits comfortably in shared buffers, so no in-memory graph is required. The cache is optional and is invalidated on commit.
- **Observability (PRD NFR / F14):** `onm_identity_decisions_total{site,outcome}`, `onm_identity_reconcile_seconds` (histogram), `onm_identity_queue_lag_seconds{site}`, `onm_identity_candidates_open{site,type}`, `onm_identity_ambiguous_identifiers{site,kind}`, `onm_endpoint_sightings_total{site,result}`. Structured logs per decision at debug level, carrying `observation_id` and `correlation_id`.
- Retention: §3.8.

## 7. Acceptance criteria

- [ ] Every scenario in [fixtures/identity/README.md](fixtures/identity/README.md) is implemented as a machine-readable fixture and passes, producing exactly the expected devices, endpoints, identifiers, candidates, decisions and audit actions.
- [ ] `score()` is a pure function with table tests that cover every row of the §3.2 catalogue, including invalid/blocked values (weight 0, reason recorded) and every conflict rule in §3.5.1.
- [ ] No code path merges two devices that both have first-party observations without an accepted candidate. A property-based test fuzzes observation orderings over the fixtures and asserts this invariant.
- [ ] Replaying any observation (same `observation_id`) changes nothing (idempotency test).
- [ ] Permuting arrival order within a job run for fixtures S01, S04, S11 and S12 yields the same final devices and identifiers.
- [ ] Merge → undo, split → undo and promote → demote round-trip to a state equal to the original (row-level comparison).
- [ ] Undo of an operation with a later dependent operation returns 409 with the blocking list.
- [ ] Two sites reporting the same serial concurrently produce exactly one RELOCATE candidate and no cross-site attach.
- [ ] Every operator identity action writes an AuditRecord with actor, target, reason and correlation ID.
- [ ] The §6 performance targets are met in the tier S benchmark (synthetic 300-device, 3,000-endpoint dataset) on the reference host.

## 8. Test plan

- **Unit:** normalisation and blocklist; `score()` table tests; candidate decision logic (pure, with in-memory state).
- **Golden fixtures:** a table-driven runner loads `docs/specs/fixtures/identity/*.yaml` (to be created by card ID-03 from the catalogue). It replays `given` state and `when` observations through the real reconciler against PostgreSQL (testcontainers) and diffs against `then`.
- **Property tests:** random permutations and duplications of fixture observations, checking the invariants (no silent merge, idempotency, monotonic last_seen).
- **Concurrency:** two workers on different sites with a shared serial; replay storms from a simulated remote-collector buffer.
- **Integration:** SNMP simulator datasets with stacks, VRRP pairs and multi-IP routers (M2 simulator work).
- **Performance:** a synthetic generator for the tier S/M datasets; benchmarks in CI (non-blocking) with thresholds checked at milestone review.
- **Fixtures needed:** the catalogue S01–S17 plus a synthetic scale dataset generator.

## 9. Work breakdown (proposed task cards)

| Card | Summary | Owns paths (proposed) | Depends on |
|---|---|---|---|
| ID-01 | Identifier normalisation, validation and built-in blocklist | `internal/identity/normalize/**` | SPEC-002 approved |
| ID-02 | Identity tables migration | `migrations/*identity*` | SPEC-001 merged |
| ID-03 | Pure `score()` + decision function + fixture YAML files + fixture runner | `internal/identity/score/**`, `docs/specs/fixtures/identity/*.yaml`, `internal/identity/fixtures_test/**` | ID-01 |
| ID-04 | Reconciler service: pending-row drain under per-site lock, global locks, idempotency, attach/create, stubs | `internal/identity/reconciler/**` | ID-02, ID-03 |
| ID-05 | Endpoint fast path, proxy-ARP detection, promotion and demotion | `internal/identity/endpoint/**` | ID-02, ID-04 |
| ID-06 | Candidates, merge, split, replace, relocate, undo + audit | `internal/identity/ops/**` | ID-04 |
| ID-07 | API handlers + review UI queue | `api/handlers/identity/**`, `web/src/features/identity/**` | ID-06, OpenAPI v0 |
| ID-08 | Identity events → topology recompute hook; identity_confidence | `internal/identity/events/**` | ID-04, topology module |
| ID-09 | Tier S/M synthetic benchmark | `test/bench/identity/**` | ID-04, ID-05 |

## 10. Risks and open questions

**Risks**
- R1 Threshold calibration is based on reasoning, not field data. Mitigation: fixtures, the re-score job (candidates only), and decision breakdowns that make tuning observable.
- R2 Vendor quirks (serial placement, ifPhysAddress semantics) will exceed the blocklist. Mitigation: the operator blocklist plus plugin-side `component` typing.
- R3 Review fatigue: too many candidates on messy networks. Mitigation: the candidate-count metric and bulk accept/reject by rule (later).
- R4 Undo complexity grows with every module that references devices. Mitigation: a single re-pointing registry that each module registers with (ID-06), plus round-trip tests.

**Settled by the cross-review (C1–C16, no longer open):** the stack model (one Device plus `device_component` members, A-2), the identity tables and kind names (C1, C2), retention (`identity_decision` 90 days, `identity_operation` 13 months; C15), observation IDs and per-site draining (C3, C9), and the `'global'` VRF default (C13).

**Open questions — accepted by owner 2026-12-02, ADR-015**
1. **Thresholds** `T_ATTACH = 80`, `T_REVIEW = 40`, `MARGIN = 20`: accept as v1 defaults (installation config override, not in the UI)?
2. **Accepted default (ADR-015) (C):** **never auto-merge** two first-party devices in v1, even when two strong IDs agree (strict reading of ADR-013). The alternative is an opt-in auto-accept above a score of 200, later.
3. **Stub absorption and endpoint promotion are automatic** (audited, undoable), on the grounds that they are not "merges of two devices". Agree?
4. **Cross-site matches** produce a RELOCATE candidate rather than an automatic move. Agree?
5. **Accepted default (ADR-015) (B):** Operator and Admin may accept or reject identity candidates; split, undo, pin and ambiguity changes are Admin-only (§5).
6. **Randomised MACs:** keep "never correlate" (privacy first), or allow DHCP client-id correlation as an opt-in?
7. **Accepted default (ADR-015) (C6):** SNMP stays built in for M2; plugins arrive in M4 in a separate container. The reconciler is unaffected either way (§4.3).
