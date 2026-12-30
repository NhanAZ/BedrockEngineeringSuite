# Passive interface capture

Passive capture observes frames exposed by a selected local network interface.
It is independent of the Bedrock proxy and does not forward, inject, modify,
or decrypt traffic. Only capture interfaces and traffic you are authorized to
observe. Captures can contain credentials, addresses and private payloads.

## Support and prerequisites

The supported backend is an operator-installed Wireshark `dumpcap` executable.
The suite does not install drivers, elevate privileges or redistribute capture
libraries. Availability depends on the operating system and the local capture
installation.

| System | Capture access | Interfaces and limits |
| --- | --- | --- |
| Windows | Npcap driver and library available to `dumpcap`; installation and administrator-only access depend on Npcap configuration. | Select an enumerated local interface. Loopback and wireless link headers may be synthetic or differ from physical frames. |
| Linux | `libpcap` and permission to open the capture socket, commonly `CAP_NET_RAW` through the distribution's capture setup. | Select an enumerated interface. Cooked capture and offload can change the view of packets. The `any` device is not a single physical interface. |
| macOS | `libpcap` and read access to the relevant BPF devices, normally provided by an administrator-managed capture installation. | Select an enumerated interface. Device and wireless capture capabilities depend on the OS and driver. |

The operator must install the capture backend separately using the platform's
supported procedure. Missing executables or drivers, denied permissions,
unavailable interfaces and unsupported output formats are reported as
unavailable or failed. The suite does not alter OS permissions. Select one
local interface explicitly. Remote capture and pipe inputs are outside this
workflow. Promiscuous and monitor modes are not requested.

## Evidence and limits

The backend exposes the bytes and timestamps delivered by the capture stack.
These are not necessarily the physical wire representation. Preserve the link
type, captured length, original length and source timestamp alongside each
frame. A shorter captured length indicates truncation. Source timestamp
precision and the capture process's observation time are separate facts.
Interface names, link types and capture metadata are meaningful only in the
context of the recorded session. Offload, buffering, driver behavior and OS
permissions can affect visibility. Packet drops may be unreported, so an
unknown drop count must remain unknown. Stopping capture or losing an interface
must leave the evidence already written available for inspection.

## Dependency and distribution choice

Using an independently installed `dumpcap` keeps capture privileges and driver
management with the platform installation. The process boundary also avoids
linking platform-specific capture libraries into the suite. The trade-offs are
an external prerequisite, process lifecycle management and less control over
driver statistics. A native implementation would require separate Linux
AF_PACKET, macOS BPF and Windows Npcap integrations and their permission and
distribution handling.

Wireshark is distributed under GPL terms and libpcap under BSD-style terms.
Npcap has separate terms, including restrictions on redistribution. Bundling
an executable or driver would require a separate distribution and licensing
review. The suite ships none of these components. Installation by the operator
does not grant permission to redistribute them.

See the [source review](research/passive-capture.md) for the platform and
backend evidence.
