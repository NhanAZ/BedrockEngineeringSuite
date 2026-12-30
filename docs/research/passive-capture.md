# Passive capture backend review

Reviewed 2026-12-30. These sources describe the capture interfaces and tools
used to choose the initial passive backend. Behavior still depends on the
installed OS, driver and tool versions.

| Source | Evidence |
| --- | --- |
| [Linux packet(7)](https://man7.org/linux/man-pages/man7/packet.7.html) | AF_PACKET raw sockets expose link headers and require `CAP_NET_RAW`; socket options expose auxiliary information and statistics. |
| [libpcap macOS notes](https://github.com/the-tcpdump-group/libpcap/blob/master/doc/README.macos) | Describes BPF device access and macOS capture limitations. Historical setup instructions are not a recommendation to change permissions. |
| [Npcap guide](https://npcap.com/guide/index.html) and [user guide](https://npcap.com/guide/npcap-users-guide.html) | Windows capture uses the installed driver and library. Installation options can restrict access to administrators. |
| [Npcap redistribution](https://npcap.com/oem/redist) | Redistribution has separate licensing conditions. No Npcap installer is bundled. |
| [dumpcap manual](https://www.wireshark.org/docs/man-pages/dumpcap.html) | Documents interface listing, explicit interface selection, non-promiscuous capture, PCAP output and stdout output. Monitor mode and remote capture are separate options. |
| [libpcap statistics](https://github.com/the-tcpdump-group/libpcap/blob/master/pcap_stats.3pcap) | Statistics vary by platform and may be unavailable. |
| [libpcap link types](https://github.com/the-tcpdump-group/libpcap/blob/master/pcap-linktype.manmisc.in) and [timestamp precision](https://github.com/the-tcpdump-group/libpcap/blob/master/pcap_set_tstamp_precision.3pcap.in) | Link type and timestamp precision need to be interpreted in the capture format's context. |
| [libpcap license](https://github.com/the-tcpdump-group/libpcap/blob/master/LICENSE) and [Wireshark COPYING](https://github.com/wireshark/wireshark/blob/master/COPYING) | Capture library and application have distinct license terms. This review does not authorize bundling either. |

The selected subprocess approach preserves the OS-provided frame stream and
keeps the privileged capture stack independently managed. It cannot promise
physical-wire fidelity or complete drop statistics. See
[passive capture support](../passive-capture.md) for the support boundary.
