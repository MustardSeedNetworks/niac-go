# Troubleshooting Guide

Common issues, error messages, and solutions for NIAC-Go.

Commands below that read `examples/` assume the shared demo catalog has been
fetched with `./scripts/sync-demo-catalog.sh --sync`; without it `examples/`
holds only its README.

## Table of Contents

- [Configuration Errors](#configuration-errors)
- [Validation Failures](#validation-failures)
- [Protocol Issues](#protocol-issues)
- [Topology Problems](#topology-problems)
- [Performance Issues](#performance-issues)
- [Network Connectivity](#network-connectivity)
- [SNMP Issues](#snmp-issues)
- [Debug Techniques](#debug-techniques)

## Configuration Errors

### Error: "Failed to parse YAML"

**Symptom:**

```text
Error: failed to load config: yaml: unmarshal errors:
  line 10: cannot unmarshal !!str `yes` into bool
```

**Cause:** YAML syntax error or incorrect data type.

**Solutions:**

1. **Boolean values** - Use lowercase `true`/`false`, not `yes`/`no`:

   ```yaml
   # ❌ Wrong
   enabled: yes

   # ✅ Correct
   enabled: true
   ```

2. **Indentation** - Use consistent 2-space indentation:

   ```yaml
   # ❌ Wrong (mixed tabs/spaces)
   devices:
   	- name: device-01
     type: switch

   # ✅ Correct
   devices:
     - name: device-01
       type: switch
   ```

3. **Strings with special characters** - Use quotes:

   ```yaml
   # ❌ Wrong
   password: p@ssw0rd:123

   # ✅ Correct
   password: "p@ssw0rd:123"
   ```

4. **Validate YAML syntax** online at https://www.yamllint.com/

### Error: "Invalid MAC address format"

**Symptom:**

```text
Error: invalid MAC address format: 00:11:22:33:44
```

**Cause:** MAC address must be 6 octets (48 bits).

**Solution:**

```yaml
# ❌ Wrong (5 octets)
mac: "00:11:22:33:44"

# ❌ Wrong (no colons)
mac: "001122334455"

# ✅ Correct
mac: "00:11:22:33:44:55"
```

### Error: "Invalid IP address format"

**Symptom:**

```text
Error: invalid IP address: 10.0.0.256
```

**Cause:** IP address octets must be 0-255.

**Solution:**

```yaml
# ❌ Wrong (octet > 255)
ips: ["10.0.0.256"]

# ❌ Wrong (IPv6 missing segments)
ips: ["2001:db8::"]

# ✅ Correct
ips: ["10.0.0.1"]
ips: ["2001:db8::1"]
```

### Error: "Duplicate device name"

**Symptom:**

```text
Error: duplicate device name: switch-01
```

**Cause:** Device names must be unique across all devices.

**Solution:**

```yaml
# ❌ Wrong
devices:
  - name: switch-01
    mac: "00:11:22:33:44:01"
  - name: switch-01  # Duplicate!
    mac: "00:11:22:33:44:02"

# ✅ Correct
devices:
  - name: switch-01
    mac: "00:11:22:33:44:01"
  - name: switch-02
    mac: "00:11:22:33:44:02"
```

### Error: "Duplicate MAC address"

**Symptom:**

```text
Error: duplicate MAC address: 00:11:22:33:44:01
```

**Cause:** Each device must have a unique MAC address.

**Solution:**

```yaml
# ❌ Wrong
devices:
  - name: switch-01
    mac: "00:11:22:33:44:01"
  - name: switch-02
    mac: "00:11:22:33:44:01"  # Duplicate!

# ✅ Correct
devices:
  - name: switch-01
    mac: "00:11:22:33:44:01"
  - name: switch-02
    mac: "00:11:22:33:44:02"
```

## Validation Failures

### Error: "bridge_priority: 5000 is not one of [0 4096 …]"

**Symptom:**

```text
configuration is invalid:
  - Config.devices[0].stp.bridge_priority: 5000 is not one of [0 4096 8192 … 61440]
```

**Cause:** Spanning tree allows only multiples of 4096, from 0 to 61440. The
lowest one becomes the root bridge.

**Solution:**

```yaml
# ❌ Wrong
stp:
  bridge_priority: 5000  # Not a multiple of 4096

# ✅ Correct (valid values)
stp:
  bridge_priority: 4096   # or 0, 8192, 12288 and so on
```

### Error: "Port-channel member already in use"

**Symptom:**

```text
Error: interface GigabitEthernet0/1 already belongs to port-channel 1
```

**Cause:** An interface can only be in one port-channel.

**Solution:**

```yaml
# ❌ Wrong
port_channels:
  - id: 1
    members: ["GigabitEthernet0/1", "GigabitEthernet0/2"]
  - id: 2
    members: ["GigabitEthernet0/1", "GigabitEthernet0/3"]  # 0/1 duplicate!

# ✅ Correct
port_channels:
  - id: 1
    members: ["GigabitEthernet0/1", "GigabitEthernet0/2"]
  - id: 2
    members: ["GigabitEthernet0/3", "GigabitEthernet0/4"]
```

### Error: "Invalid VLAN ID"

**Symptom:**

```text
Error: invalid VLAN ID: 5000 (must be 1-4094)
```

**Cause:** VLAN IDs must be within valid range and avoid reserved values.

**Solution:**

```yaml
# ❌ Wrong
trunk_ports:
  - interface: "GigabitEthernet0/1"
    vlans: [1, 10, 5000]  # 5000 > 4094

# ❌ Wrong (reserved VLANs)
trunk_ports:
  - interface: "GigabitEthernet0/1"
    vlans: [1, 1002, 1003]  # 1002-1005 reserved

# ✅ Correct
trunk_ports:
  - interface: "GigabitEthernet0/1"
    vlans: [1, 10, 20, 30, 40]
```

### Error: "Remote device not found"

**Symptom:**

```text
Warning: remote device 'switch-03' not found in configuration
```

**Cause:** Referenced device doesn't exist in devices list.

**Solution:**

```yaml
# ❌ Wrong
devices:
  - name: switch-01
    trunk_ports:
      - interface: "GigabitEthernet0/1"
        remote_device: "switch-03"  # Doesn't exist!

# ✅ Correct
devices:
  - name: switch-01
    trunk_ports:
      - interface: "GigabitEthernet0/1"
        remote_device: "switch-02"
  - name: switch-02
    trunk_ports:
      - interface: "GigabitEthernet0/1"
        remote_device: "switch-01"
```

### Error: "DHCP pool overlap"

**Symptom:**

```text
Error: DHCP pools overlap: 10.0.10.100-10.0.10.200 and 10.0.10.150-10.0.10.250
```

**Cause:** DHCP address pools must not overlap.

**Solution:**

```yaml
# ❌ Wrong
dhcp:
  pools:
    - network: "10.0.10.0/24"
      range_start: "10.0.10.100"
      range_end: "10.0.10.200"
    - network: "10.0.10.0/24"
      range_start: "10.0.10.150"  # Overlaps with first pool!
      range_end: "10.0.10.250"

# ✅ Correct
dhcp:
  pools:
    - network: "10.0.10.0/24"
      range_start: "10.0.10.100"
      range_end: "10.0.10.200"
    - network: "10.0.10.0/24"
      range_start: "10.0.10.201"  # No overlap
      range_end: "10.0.10.250"
```

## Protocol Issues

### LLDP neighbors not appearing

**Symptoms:**

- `lldpcli show neighbors` shows no results
- Neighbors expected but not discovered

**Diagnosis:**

1. **Check LLDP is enabled:**

   ```yaml
   lldp:
     enabled: true  # Must be true
   ```

2. **Verify NIAC-Go is running:**

   ```bash
   ps aux | grep niac
   ```

3. **Check debug output:**

   ```bash
   sudo niac daemon --once -d 3 en0 config.yaml --attachment-policy en0=direct
   ```

4. **Monitor LLDP traffic:**

   ```bash
   sudo tcpdump -i en0 ether proto 0x88cc
   ```

**Common Causes:**

- LLDP not enabled on remote device
- Wrong network interface specified
- Firewall blocking multicast traffic
- Advertisement interval too long (increase with `--debug`)

**Solution:**

```yaml
# Ensure both ends have LLDP enabled
devices:
  - name: switch-01
    lldp:
      enabled: true
      advertise_interval: 30
  - name: switch-02
    lldp:
      enabled: true
      advertise_interval: 30
```

### CDP not working with LLDP enabled

**Symptom:** CDP neighbors not appearing when LLDP is also enabled.

**Cause:** Only one discovery protocol enabled at a time by default.

**Solution:** Enable both protocols explicitly:

```yaml
devices:
  - name: cisco-switch
    lldp:
      enabled: true
    cdp:
      enabled: true  # Both can be enabled simultaneously
```

### SNMP queries timing out

**Symptoms:**

```bash
$ snmpget -v2c -c public 10.0.0.1 sysName.0
Timeout: No Response from 10.0.0.1
```

**Diagnosis:**

1. **Verify SNMP agent enabled:**

   ```yaml
   snmp_agent:
     enabled: true
     community: "public"
   ```

2. **Check community string:**

   ```bash
   # Wrong community
   snmpget -v2c -c public 10.0.0.1 sysName.0  # ❌

   # Correct community
   snmpget -v2c -c niac-go-ro 10.0.0.1 sysName.0  # ✅
   ```

3. **Verify device is reachable:**

   ```bash
   ping 10.0.0.1
   ```

4. **Check debug output:**

   ```bash
   sudo niac daemon --once -d 3 en0 config.yaml --attachment-policy en0=direct
   ```

**Solution:**

```yaml
snmp_agent:
  enabled: true
  community: "niac-go-ro"  # Use this community string
```

### SNMP traps not received

**Symptoms:** Trap receiver not receiving trap messages.

**Diagnosis:**

1. **Verify trap configuration:**

   ```yaml
   snmp_agent:
     traps:
       enabled: true
       receivers: ["10.100.0.100:162"]  # Correct IP and port?
       community: "trap-community"
   ```

2. **Check trap receiver is listening:**

   ```bash
   # On trap receiver
   sudo snmptrapd -f -Lo
   ```

3. **Verify trap triggers are enabled:**

   ```yaml
   snmp_agent:
     traps:
       link_state:
         enabled: true
         link_down: true
         link_up: true
   ```

4. **Configure and use the device CLI to shut or restore an interface.** The
   password stays in the process environment, not in YAML:

   ```yaml
   devices:
     - name: edge-router
       ssh:
         enabled: true
         username: "admin"
         password_env: "NIAC_SSH_EDGE_ROUTER_PASSWORD"
   ```

   Set `NIAC_SSH_EDGE_ROUTER_PASSWORD` in the NIAC process or service environment,
   then start or restart NIAC. From a client shell:

   ```text
   ssh -T admin@10.10.200.1
   # enable
   # configure terminal
   # interface Gi0/1
   # shutdown
   # no shutdown
   ```

**Solution:**

```yaml
snmp_agent:
  traps:
    enabled: true
    receivers: ["10.100.0.100:162"]
    community: "trap-community"
    link_state:
      enabled: true
      link_down: true
      link_up: true
```

### DHCP clients not receiving leases

**Symptoms:** DHCP clients not getting IP addresses.

**Diagnosis:**

1. **Verify DHCP server enabled:**

   ```yaml
   dhcp:
     enabled: true
   ```

2. **Check pool configuration:**

   ```yaml
   dhcp:
     pools:
       - network: "10.0.10.0/24"
         range_start: "10.0.10.100"
         range_end: "10.0.10.200"
         gateway: "10.0.0.1"
   ```

3. **Monitor DHCP traffic:**

   ```bash
   sudo tcpdump -i en0 port 67 or port 68
   ```

4. **Check debug output:**

   ```bash
   sudo niac daemon --once -d 3 en0 config.yaml --attachment-policy en0=direct
   ```

**Common Causes:**

- DHCP pool exhausted (all IPs assigned)
- Client on wrong subnet
- Firewall blocking DHCP ports (67/68)
- Gateway IP incorrect

**Solution:**

```yaml
dhcp:
  enabled: true
  pools:
    - network: "10.0.10.0/24"
      range_start: "10.0.10.100"
      range_end: "10.0.10.200"
      gateway: "10.0.10.1"  # Correct gateway in same subnet
      dns_servers: ["10.0.0.1"]
      lease_time: 86400
```

### DNS queries not resolving

**Symptoms:** DNS queries failing or returning NXDOMAIN.

**Diagnosis:**

1. **Verify DNS server enabled:**

   ```yaml
   dns:
     enabled: true
   ```

2. **Check forward records:**

   ```yaml
   dns:
     forward_records:
       - name: "router.example.com"
         ip: "10.0.0.1"
   ```

3. **Test DNS query:**

   ```bash
   # Wrong domain
   dig @10.0.0.1 wrong.example.com  # NXDOMAIN

   # Correct domain
   dig @10.0.0.1 router.example.com  # Should return 10.0.0.1
   ```

4. **Monitor DNS traffic:**

   ```bash
   sudo tcpdump -i en0 port 53
   ```

**Solution:**

```yaml
dns:
  enabled: true
  forward_records:
    - name: "router.example.com"  # Use full FQDN
      ip: "10.0.0.1"
      ttl: 3600
```

## Topology Problems

### Port-channel not forming

**Symptoms:** Port-channel interfaces not coming up.

**Diagnosis:**

1. **Check LACP mode compatibility:**

   ```yaml
   # ❌ Wrong: passive on both ends (needs one active)
   device-01:
     port_channels:
       - mode: "passive"
   device-02:
     port_channels:
       - mode: "passive"

   # ✅ Correct: active on both ends
   device-01:
     port_channels:
       - mode: "active"
   device-02:
     port_channels:
       - mode: "active"
   ```

2. **Verify member interfaces exist:**

   ```yaml
   port_channels:
     - id: 1
       members: ["GigabitEthernet0/1", "GigabitEthernet0/2"]
   ```

3. **Check member interface status:**

   ```bash
   sudo niac daemon --once -d 3 en0 config.yaml --attachment-policy en0=direct
   ```

**LACP Mode Combinations:**

| Device 1 | Device 2 | Result |
| ---------- | ---------- | -------- |
| active | active | ✅ Works (best) |
| active | passive | ✅ Works |
| passive | passive | ❌ Fails |
| on | on | ✅ Works (no LACP) |
| active | on | ❌ Fails (mismatch) |

**Solution:**

```yaml
# Use active mode on both ends
devices:
  - name: switch-01
    port_channels:
      - id: 1
        members: ["GigabitEthernet0/1", "GigabitEthernet0/2"]
        mode: "active"
  - name: switch-02
    port_channels:
      - id: 1
        members: ["GigabitEthernet0/1", "GigabitEthernet0/2"]
        mode: "active"
```

### VLANs not passing traffic on trunk

**Symptoms:** VLAN traffic not crossing trunk link.

**Diagnosis:**

1. **Verify VLAN in allowed list:**

   ```yaml
   trunk_ports:
     - interface: "GigabitEthernet0/1"
       vlans: [1, 10, 20, 30]  # Is your VLAN here?
   ```

2. **Check both ends of trunk:**

   ```yaml
   # Both devices must allow same VLANs
   device-01:
     trunk_ports:
       - vlans: [1, 10, 20, 30]
   device-02:
     trunk_ports:
       - vlans: [1, 10, 20, 30]  # Must match
   ```

3. **Verify native VLAN matches:**

   ```yaml
   device-01:
     trunk_ports:
       - native_vlan: 1
   device-02:
     trunk_ports:
       - native_vlan: 1  # Must match
   ```

**Solution:**

```yaml
devices:
  - name: switch-01
    trunk_ports:
      - interface: "GigabitEthernet0/1"
        vlans: [1, 10, 20, 30, 40]  # Add missing VLANs
        native_vlan: 1
        remote_device: "switch-02"

  - name: switch-02
    trunk_ports:
      - interface: "GigabitEthernet0/1"
        vlans: [1, 10, 20, 30, 40]  # Match exactly
        native_vlan: 1
        remote_device: "switch-01"
```

### STP topology not converging

**Symptoms:** STP taking too long to converge or loops forming.

**Diagnosis:**

1. **Check STP version:**

   ```yaml
   stp:
     version: "rstp"  # Use RSTP for fast convergence
   ```

2. **Verify root bridge priority:**

   ```yaml
   # Root bridge should have lowest priority
   root-switch:
     stp:
       bridge_priority: 4096  # Lowest

   secondary-switch:
     stp:
       bridge_priority: 8192  # Higher than root
   ```

3. **Check STP timers:**

   ```yaml
   stp:
     hello_time: 2     # Default
     max_age: 20       # Default
     forward_delay: 15 # Default
   ```

4. **Monitor STP:**

   ```bash
   sudo niac daemon --once -d 3 en0 config.yaml --attachment-policy en0=direct
   sudo tcpdump -i en0 ether dst 01:80:c2:00:00:00
   ```

**Solution:**

```yaml
devices:
  - name: root-bridge
    stp:
      enabled: true
      bridge_priority: 4096  # Force as root
      version: "rstp"        # Fast convergence

  - name: backup-bridge
    stp:
      enabled: true
      bridge_priority: 8192  # Backup root
      version: "rstp"

  - name: access-switch
    stp:
      enabled: true
      bridge_priority: 32768  # Default
      version: "rstp"
```

## Performance Issues

### High CPU usage

**Symptoms:** NIAC-Go consuming excessive CPU.

**Diagnosis:**

1. **Check packet rate:**

   ```bash
   # Monitor packet rate
   sudo niac daemon --once en0 config.yaml --attachment-policy en0=direct
   ```

2. **Identify traffic sources:**
   - Too many devices
   - Aggressive advertisement intervals

**Solutions:**

1. **Increase advertisement intervals:**

   ```yaml
   lldp:
     advertise_interval: 60  # Instead of 30
   cdp:
     advertise_interval: 120  # Instead of 60
   ```

2. **Limit device count:**
   - Consider splitting configuration into multiple runs

### High memory usage

**Symptoms:** NIAC-Go consuming excessive memory.

**Diagnosis:**

1. **Check walk file sizes:**

   ```bash
   ls -lh examples/device_walks_sanitized/cisco/*.walk
   ```

2. **Monitor memory:**

   ```bash
   ps aux | grep niac
   top -pid $(pgrep niac)
   ```

**Solutions:**

1. **Use smaller walk files:**
   - Remove unnecessary OIDs from walk files
   - Use device-specific walk files

2. **Reduce device count:**
   - Split large configurations

### Slow startup time

**Symptoms:** NIAC-Go takes long time to start.

**Causes:**

- Large walk files loading
- Many devices configured
- Complex topology validation

**Solutions:**

1. **Use `--dry-run` for validation only:**

   ```bash
   niac --dry-run lo0 config.yaml
   ```

2. **Optimize walk files:**
   - Use sanitized walk files (smaller)
   - Remove unused MIB tables

## Network Connectivity

### Cannot ping device IPs

**Symptoms:** `ping 10.0.0.1` fails even though ICMP enabled.

**Diagnosis:**

1. **Verify ICMP enabled:**

   ```yaml
   icmp:
     enabled: true
   ```

2. **Check device is running:**

   ```bash
   ps aux | grep niac
   ```

3. **Verify IP address:**

   ```yaml
   ips: ["10.0.0.1"]  # Correct IP?
   ```

4. **Check network interface:**

   ```bash
   # Are you running on correct interface?
   sudo niac daemon --once en0 config.yaml --attachment-policy en0=direct  # Not lo0!
   ```

5. **Check routing:**

   ```bash
   # Is device on same network?
   ip route get 10.0.0.1
   ```

**Solution:**

```bash
# Run NiAC-Go on correct interface
sudo niac daemon --once en0 config.yaml --attachment-policy en0=direct  # Physical interface

# Enable ICMP
devices:
  - name: device-01
    ips: ["10.0.0.1"]
    icmp:
      enabled: true
```

### Interface permission denied

**Symptom:**

```text
Error: failed to open interface en0: permission denied
```

**Cause:** Packet capture requires root/administrator privileges.

**Solution:**

```bash
# ❌ Wrong
niac daemon --once en0 config.yaml --attachment-policy en0=direct

# ✅ Correct
sudo niac daemon --once en0 config.yaml --attachment-policy en0=direct
```

### Interface not found

**Symptom:**

```text
Error: interface en0 not found
```

**Diagnosis:**

1. **List available interfaces:**

   ```bash
   # macOS
   ifconfig -l

   # Linux
   ip link show

   # Windows
   ipconfig /all
   ```

2. **Common interface names:**
   - macOS: `en0`, `en1`
   - Linux: `eth0`, `ens33`, `ens192`
   - Windows: `Ethernet`, `Wi-Fi`

**Solution:**

```bash
# Use correct interface name
sudo niac daemon --once eth0 config.yaml --attachment-policy eth0=direct  # Linux
sudo niac daemon --once en0 config.yaml --attachment-policy en0=direct   # macOS
```

## SNMP Issues

### Walk file not found

**Symptom:**

```text
Error: walk file not found: device_walks/cisco/c3850.walk
```

**Cause:** Walk file path incorrect or file doesn't exist.

**Solution:**

1. **Check file exists:**

   ```bash
   ls -l examples/device_walks_sanitized/cisco/
   ```

2. **Use correct path:**

   ```yaml
   # ❌ Wrong (missing examples/)
   snmp_agent:
     walk_file: "device_walks_sanitized/cisco/niac-cisco-c3850.walk"

   # ✅ Correct (from project root)
   snmp_agent:
     walk_file: "examples/device_walks_sanitized/cisco/niac-cisco-c3850.walk"

   # ✅ Correct (absolute path)
   snmp_agent:
     walk_file: "/full/path/to/niac-cisco-c3850.walk"
   ```

### Walk file parse errors

**Symptom:**

```text
Error: failed to parse walk file: invalid OID format
```

**Cause:** Corrupted or malformed walk file.

**Solutions:**

1. **Use sanitized walk files:**

   ```yaml
   # Prefer sanitized versions
   walk_file: "examples/device_walks_sanitized/cisco/niac-cisco-c3850.walk"
   ```

2. **Regenerate walk file:**

   ```bash
   # Sanitize walk file
   niac sanitize --input original.walk --output sanitized.walk
   ```

3. **Capture new walk:**

   ```bash
   # Capture from real device
   snmpwalk -v2c -c public 10.0.0.1 . > device.walk
   ```

## Debug Techniques

### Enable protocol debug output

Verbosity is one global level, not one switch per protocol: every handler
reads the same level.

```bash
# Raise verbosity for a single-shot run
sudo niac daemon --once -d 3 en0 config.yaml --attachment-policy en0=direct

# Or change it on a running daemon, without restarting the simulation
curl -sk -X PUT https://localhost:8445/api/v1/debug/level \
  -H "Authorization: Bearer $NIAC_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"level":"trace"}'

# Levels: 0 quiet, 1 normal, 2 verbose, 3 trace
```

### Capture and analyze traffic

```bash
# Capture all traffic
sudo tcpdump -i en0 -w capture.pcap

# Capture specific protocols
sudo tcpdump -i en0 ether proto 0x88cc  # LLDP
sudo tcpdump -i en0 ether dst 01:00:0c:cc:cc:cc  # CDP
sudo tcpdump -i en0 port 161 or port 162  # SNMP
sudo tcpdump -i en0 port 67 or port 68   # DHCP
sudo tcpdump -i en0 port 53              # DNS
sudo tcpdump -i en0 icmp                 # ICMP

# Analyze in Wireshark
wireshark capture.pcap
```

### Use dry-run mode

```bash
# Validate configuration without running
niac --dry-run lo0 config.yaml

# Shows:
# - Configuration validation results
# - Enabled protocols
# - Device summary
# - Topology validation
```

### Error injection

Fault injection lives in the web UI (Tools → Fault injection) and the
`/api/v1/faults` API, against a running `niac daemon`.

```bash
sudo niac daemon
# then open https://localhost:8445

# Use to:
# - Test SNMP trap triggers
# - Simulate interface failures
# - Test error conditions
```

### Check logs and output

```bash
# Run with verbose output
sudo niac daemon --once -d 3 en0 config.yaml --attachment-policy en0=direct

# Monitor system logs (macOS)
log show --predicate 'process == "niac"' --last 1h

# Monitor system logs (Linux)
journalctl -u niac -f

# Check for errors
sudo niac daemon --once en0 config.yaml --attachment-policy en0=direct 2>&1 | grep -i error
```

## Getting Help

If you're still experiencing issues:

1. **Check GitHub Issues:** https://github.com/MustardSeedNetworks/niac-go/issues
2. **Review Examples:** `examples/` directory
3. **Read Documentation:**
   - [Protocol Guide](PROTOCOL_GUIDE.md)
   - [Topology Guide](TOPOLOGY_GUIDE.md)
   - [API Reference](API_REFERENCE.md)
4. **Create Issue:** Include configuration, error messages, and debug output

## See Also

- [Protocol Configuration Guide](PROTOCOL_GUIDE.md)
- [Topology Configuration Guide](TOPOLOGY_GUIDE.md)
- [API Reference](API_REFERENCE.md)
- [Environment Simulation Guide](ENVIRONMENTS.md)
