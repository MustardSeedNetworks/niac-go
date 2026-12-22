# MIB module coverage of the starter walks

Plan row F9(c). Each score is the readable, non-obsolete objects of a standard
MIB module that the walk answers at least one instance of, out of all the module
declares. A module no object of which is answered is left out. Vendor modules are
not scored: see `docs/MIB_FACTS.md`.

Regenerate:

```bash
NIAC_MIB_COVERAGE_UPDATE=1 go test ./internal/protocols/snmp -run TestMIBModuleCoverage
```

| Walk | Source | Bindings | Modules | Standard objects answered |
| --- | --- | ---: | ---: | ---: |
| `cisco-c3750-03.walk` | captured | 67607 | 24 | 491 |
| `cisco-c3560-01-r58.walk` | captured | 32333 | 24 | 469 |
| `cisco-c3750-02-r64.walk` | captured | 32720 | 24 | 458 |
| `brocade-icx6610-24f-01.walk` | captured | 23122 | 24 | 375 |
| `3com-superstack-03.walk` | captured | 16787 | 21 | 355 |
| `vmware-esxi-01.walk` | captured | 4487 | 10 | 289 |
| `voip-device-01.walk` | captured | 8988 | 15 | 264 |
| `oracle-linux-01.walk` | captured | 9387 | 11 | 256 |
| `huawei-versatile-01.walk` | captured | 2922 | 8 | 182 |
| `mikrotik-routeros-7161-chr.walk` | captured | 530 | 11 | 144 |
| `netgear-gsm7212-managed-01.walk` | captured | 1222 | 6 | 135 |
| `arista-7280sr3-48yc8-01.walk` | generated | 326 | 2 | 14 |
| `aruba-cx8360-48y8c-01.walk` | generated | 326 | 2 | 14 |
| `dell-s5248f-on-01.walk` | generated | 326 | 2 | 14 |
| `extreme-x465-48w-01.walk` | generated | 326 | 2 | 14 |
| `fortinet-fs-548d-fpoe-01.walk` | generated | 326 | 2 | 14 |
| `hpe-aruba-2930f-48g-01.walk` | generated | 326 | 2 | 14 |
| `juniper-qfx5100-48s-01.walk` | generated | 328 | 2 | 14 |
| `meraki-ms425-01.walk` | generated | 326 | 2 | 14 |
| `paloalto-pa-01.walk` | generated | 74 | 2 | 14 |
| `cisco-c2948-01.walk` | generated | 65 | 2 | 9 |

## cisco-c3750-03.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| BGP4-MIB | 41 | 41 | 100% |
| BRIDGE-MIB | 42 | 47 | 89% |
| ENTITY-MIB | 25 | 29 | 86% |
| EtherLike-MIB | 16 | 34 | 47% |
| HC-RMON-MIB | 1 | 149 | 0% |
| IEEE8021-PAE-MIB | 32 | 78 | 41% |
| IEEE8023-LAG-MIB | 32 | 128 | 25% |
| IF-MIB | 35 | 53 | 66% |
| IP-MIB | 55 | 210 | 26% |
| IPMROUTE-STD-MIB | 2 | 32 | 6% |
| LLDP-MIB | 24 | 48 | 50% |
| MSDP-MIB | 3 | 44 | 6% |
| NOTIFICATION-LOG-MIB | 4 | 31 | 12% |
| OSPF-MIB | 79 | 154 | 51% |
| PIM-MIB | 5 | 31 | 16% |
| POWER-ETHERNET-MIB | 17 | 17 | 100% |
| RFC1213-MIB | 16 | 36 | 44% |
| RMON2-MIB | 10 | 171 | 5% |
| SNMP-FRAMEWORK-MIB | 4 | 4 | 100% |
| SNMP-MPD-MIB | 3 | 3 | 100% |
| SNMP-TARGET-MIB | 3 | 17 | 17% |
| SNMPv2-MIB | 17 | 20 | 85% |
| TCP-MIB | 19 | 24 | 79% |
| UDP-MIB | 6 | 9 | 66% |

## cisco-c3560-01-r58.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| BGP4-MIB | 41 | 41 | 100% |
| BRIDGE-MIB | 13 | 47 | 27% |
| ENTITY-MIB | 25 | 29 | 86% |
| EtherLike-MIB | 16 | 34 | 47% |
| HC-RMON-MIB | 1 | 149 | 0% |
| IEEE8021-PAE-MIB | 31 | 78 | 39% |
| IEEE8023-LAG-MIB | 32 | 128 | 25% |
| IF-MIB | 43 | 53 | 81% |
| IP-MIB | 55 | 210 | 26% |
| IPMROUTE-STD-MIB | 2 | 32 | 6% |
| LLDP-MIB | 24 | 48 | 50% |
| MSDP-MIB | 3 | 44 | 6% |
| NOTIFICATION-LOG-MIB | 4 | 31 | 12% |
| OSPF-MIB | 79 | 154 | 51% |
| PIM-MIB | 5 | 31 | 16% |
| POWER-ETHERNET-MIB | 17 | 17 | 100% |
| RFC1213-MIB | 16 | 36 | 44% |
| RMON2-MIB | 10 | 171 | 5% |
| SNMP-FRAMEWORK-MIB | 4 | 4 | 100% |
| SNMP-MPD-MIB | 3 | 3 | 100% |
| SNMP-TARGET-MIB | 3 | 17 | 17% |
| SNMPv2-MIB | 17 | 20 | 85% |
| TCP-MIB | 19 | 24 | 79% |
| UDP-MIB | 6 | 9 | 66% |

## cisco-c3750-02-r64.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| BGP4-MIB | 41 | 41 | 100% |
| BRIDGE-MIB | 13 | 47 | 27% |
| ENTITY-MIB | 25 | 29 | 86% |
| EtherLike-MIB | 16 | 34 | 47% |
| HC-RMON-MIB | 1 | 149 | 0% |
| IEEE8021-PAE-MIB | 31 | 78 | 39% |
| IEEE8023-LAG-MIB | 32 | 128 | 25% |
| IF-MIB | 43 | 53 | 81% |
| IP-MIB | 55 | 210 | 26% |
| IPMROUTE-STD-MIB | 2 | 32 | 6% |
| LLDP-MIB | 24 | 48 | 50% |
| MSDP-MIB | 3 | 44 | 6% |
| NOTIFICATION-LOG-MIB | 4 | 31 | 12% |
| OSPF-MIB | 68 | 154 | 44% |
| PIM-MIB | 5 | 31 | 16% |
| POWER-ETHERNET-MIB | 17 | 17 | 100% |
| RFC1213-MIB | 16 | 36 | 44% |
| RMON2-MIB | 10 | 171 | 5% |
| SNMP-FRAMEWORK-MIB | 4 | 4 | 100% |
| SNMP-MPD-MIB | 3 | 3 | 100% |
| SNMP-TARGET-MIB | 3 | 17 | 17% |
| SNMPv2-MIB | 17 | 20 | 85% |
| TCP-MIB | 19 | 24 | 79% |
| UDP-MIB | 6 | 9 | 66% |

## brocade-icx6610-24f-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| BGP4-MIB | 3 | 41 | 7% |
| BRIDGE-MIB | 15 | 47 | 31% |
| EtherLike-MIB | 23 | 34 | 67% |
| IF-MIB | 45 | 53 | 84% |
| IP-FORWARD-MIB | 17 | 30 | 56% |
| IP-MIB | 55 | 210 | 26% |
| IPMROUTE-STD-MIB | 1 | 32 | 3% |
| IPV6-MIB | 6 | 60 | 10% |
| LLDP-EXT-DOT1-MIB | 4 | 14 | 28% |
| LLDP-EXT-DOT3-MIB | 8 | 27 | 29% |
| LLDP-MIB | 34 | 48 | 70% |
| OSPF-MIB | 14 | 154 | 9% |
| P-BRIDGE-MIB | 15 | 22 | 68% |
| PIM-MIB | 1 | 31 | 3% |
| Q-BRIDGE-MIB | 24 | 57 | 42% |
| RMON-MIB | 43 | 167 | 25% |
| SNMP-FRAMEWORK-MIB | 4 | 4 | 100% |
| SNMP-MPD-MIB | 3 | 3 | 100% |
| SNMP-TARGET-MIB | 3 | 17 | 17% |
| SNMP-USER-BASED-SM-MIB | 7 | 18 | 38% |
| SNMP-VIEW-BASED-ACM-MIB | 5 | 15 | 33% |
| SNMPv2-MIB | 20 | 20 | 100% |
| TCP-MIB | 19 | 24 | 79% |
| UDP-MIB | 6 | 9 | 66% |

## 3com-superstack-03.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| BRIDGE-MIB | 41 | 47 | 87% |
| DISMAN-PING-MIB | 21 | 36 | 58% |
| ENTITY-MIB | 26 | 29 | 89% |
| EtherLike-MIB | 23 | 34 | 67% |
| HC-RMON-MIB | 16 | 149 | 10% |
| IEEE8023-LAG-MIB | 1 | 128 | 0% |
| IF-MIB | 43 | 53 | 81% |
| IP-FORWARD-MIB | 17 | 30 | 56% |
| IP-MIB | 55 | 210 | 26% |
| P-BRIDGE-MIB | 5 | 22 | 22% |
| Q-BRIDGE-MIB | 13 | 57 | 22% |
| RFC1213-MIB | 16 | 36 | 44% |
| RIPv2-MIB | 2 | 21 | 9% |
| RMON-MIB | 21 | 167 | 12% |
| SNMP-FRAMEWORK-MIB | 4 | 4 | 100% |
| SNMP-MPD-MIB | 3 | 3 | 100% |
| SNMP-NOTIFICATION-MIB | 4 | 11 | 36% |
| SNMP-TARGET-MIB | 3 | 17 | 17% |
| SNMPv2-MIB | 16 | 20 | 80% |
| TCP-MIB | 19 | 24 | 79% |
| UDP-MIB | 6 | 9 | 66% |

## vmware-esxi-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| ENTITY-MIB | 22 | 29 | 75% |
| HOST-RESOURCES-MIB | 54 | 61 | 88% |
| IEEE8023-LAG-MIB | 12 | 128 | 9% |
| IF-MIB | 45 | 53 | 84% |
| IP-FORWARD-MIB | 14 | 30 | 46% |
| IP-MIB | 98 | 210 | 46% |
| SNMP-MPD-MIB | 3 | 3 | 100% |
| SNMPv2-MIB | 17 | 20 | 85% |
| TCP-MIB | 17 | 24 | 70% |
| UDP-MIB | 7 | 9 | 77% |

## voip-device-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| HOST-RESOURCES-MIB | 54 | 61 | 88% |
| IF-MIB | 17 | 53 | 32% |
| IP-MIB | 53 | 210 | 25% |
| RFC1213-MIB | 15 | 36 | 41% |
| SNMP-FRAMEWORK-MIB | 4 | 4 | 100% |
| SNMP-MPD-MIB | 3 | 3 | 100% |
| SNMP-NOTIFICATION-MIB | 4 | 11 | 36% |
| SNMP-PROXY-MIB | 8 | 8 | 100% |
| SNMP-TARGET-MIB | 9 | 17 | 52% |
| SNMP-USER-BASED-SM-MIB | 7 | 18 | 38% |
| SNMP-VIEW-BASED-ACM-MIB | 2 | 15 | 13% |
| SNMPv2-MIB | 16 | 20 | 80% |
| SYSAPPL-MIB | 47 | 47 | 100% |
| TCP-MIB | 19 | 24 | 79% |
| UDP-MIB | 6 | 9 | 66% |

## oracle-linux-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| EtherLike-MIB | 7 | 34 | 20% |
| HOST-RESOURCES-MIB | 57 | 61 | 93% |
| IF-MIB | 42 | 53 | 79% |
| IP-FORWARD-MIB | 15 | 30 | 50% |
| IP-MIB | 60 | 210 | 28% |
| MTA-MIB | 15 | 49 | 30% |
| RFC1213-MIB | 11 | 36 | 30% |
| RMON-MIB | 2 | 167 | 1% |
| SNMPv2-MIB | 18 | 20 | 90% |
| TCP-MIB | 22 | 24 | 91% |
| UDP-MIB | 7 | 9 | 77% |

## huawei-versatile-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| BRIDGE-MIB | 34 | 47 | 72% |
| EtherLike-MIB | 16 | 34 | 47% |
| IF-MIB | 23 | 53 | 43% |
| IP-MIB | 55 | 210 | 26% |
| RFC1213-MIB | 16 | 36 | 44% |
| SNMPv2-MIB | 13 | 20 | 65% |
| TCP-MIB | 19 | 24 | 79% |
| UDP-MIB | 6 | 9 | 66% |

## mikrotik-routeros-7161-chr.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| BRIDGE-MIB | 1 | 47 | 2% |
| ENTITY-MIB | 15 | 29 | 51% |
| HOST-RESOURCES-MIB | 18 | 61 | 29% |
| IF-MIB | 38 | 53 | 71% |
| IP-FORWARD-MIB | 17 | 30 | 56% |
| IP-MIB | 11 | 210 | 5% |
| IPV6-MIB | 27 | 60 | 45% |
| LLDP-MIB | 7 | 48 | 14% |
| SNMP-FRAMEWORK-MIB | 1 | 4 | 25% |
| SNMPv2-MIB | 7 | 20 | 35% |
| UPS-MIB | 2 | 55 | 3% |

## netgear-gsm7212-managed-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| IEEE8021-PAE-MIB | 46 | 78 | 58% |
| IEEE8023-LAG-MIB | 32 | 128 | 25% |
| IF-MIB | 21 | 53 | 39% |
| IP-MIB | 24 | 210 | 11% |
| RFC1213-MIB | 4 | 36 | 11% |
| SNMPv2-MIB | 8 | 20 | 40% |

## arista-7280sr3-48yc8-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| IF-MIB | 7 | 53 | 13% |
| SNMPv2-MIB | 7 | 20 | 35% |

## aruba-cx8360-48y8c-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| IF-MIB | 7 | 53 | 13% |
| SNMPv2-MIB | 7 | 20 | 35% |

## dell-s5248f-on-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| IF-MIB | 7 | 53 | 13% |
| SNMPv2-MIB | 7 | 20 | 35% |

## extreme-x465-48w-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| IF-MIB | 7 | 53 | 13% |
| SNMPv2-MIB | 7 | 20 | 35% |

## fortinet-fs-548d-fpoe-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| IF-MIB | 7 | 53 | 13% |
| SNMPv2-MIB | 7 | 20 | 35% |

## hpe-aruba-2930f-48g-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| IF-MIB | 7 | 53 | 13% |
| SNMPv2-MIB | 7 | 20 | 35% |

## juniper-qfx5100-48s-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| IF-MIB | 7 | 53 | 13% |
| SNMPv2-MIB | 7 | 20 | 35% |

## meraki-ms425-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| IF-MIB | 7 | 53 | 13% |
| SNMPv2-MIB | 7 | 20 | 35% |

## paloalto-pa-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| IF-MIB | 7 | 53 | 13% |
| SNMPv2-MIB | 7 | 20 | 35% |

## cisco-c2948-01.walk

| Module | Answered | Declared | Score |
| --- | ---: | ---: | ---: |
| IF-MIB | 2 | 53 | 3% |
| SNMPv2-MIB | 7 | 20 | 35% |
