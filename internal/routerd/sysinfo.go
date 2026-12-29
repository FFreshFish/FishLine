package routerd

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// SystemStatus captures live side-router hardware, OS, LAN/gateway, and
// multi-proxy coexistence state.
type SystemStatus struct {
	Hostname      string   `json:"hostname"`
	OSName        string   `json:"osName"`
	Kernel        string   `json:"kernel"`
	Arch          string   `json:"arch"`
	CPUCores      int      `json:"cpuCores"`
	LoadAvg       string   `json:"loadAvg"`
	UptimeSec     int64    `json:"uptimeSec"`
	MemTotalMB    int64    `json:"memTotalMB"`
	MemUsedMB     int64    `json:"memUsedMB"`
	MemAvailMB    int64    `json:"memAvailMB"`
	LanIP         string   `json:"lanIp"`
	Gateway       string   `json:"gateway"`
	TunIface      string   `json:"tunIface"`
	CoexistApps   []string `json:"coexistApps"`
	DaemonRSSMB   float64  `json:"daemonRssMB"`
	CoreRSSBytes  int64    `json:"coreRssBytes"`
	OpenClashMode string   `json:"openClashMode"`
}

func ReadSystemStatus() SystemStatus {
	st := SystemStatus{
		Arch:     runtime.GOARCH,
		CPUCores: runtime.NumCPU(),
	}
	if h, err := os.Hostname(); err == nil {
		st.Hostname = h
	}
	if raw, err := os.ReadFile("/etc/openwrt_release"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "DISTRIB_DESCRIPTION=") {
				st.OSName = strings.Trim(strings.TrimPrefix(line, "DISTRIB_DESCRIPTION="), "'\"\r ")
				break
			}
		}
	}
	if st.OSName == "" {
		st.OSName = runtime.GOOS + "/" + runtime.GOARCH
	}
	if out, err := exec.Command("uname", "-r").Output(); err == nil {
		st.Kernel = strings.TrimSpace(string(out))
	}
	if raw, err := os.ReadFile("/proc/loadavg"); err == nil {
		f := strings.Fields(string(raw))
		if len(f) >= 3 {
			st.LoadAvg = strings.Join(f[:3], " ")
		}
	}
	if raw, err := os.ReadFile("/proc/uptime"); err == nil {
		f := strings.Fields(string(raw))
		if len(f) > 0 {
			if v, err := strconv.ParseFloat(f[0], 64); err == nil {
				st.UptimeSec = int64(v)
			}
		}
	}
	if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
		vals := map[string]int64{}
		for _, line := range strings.Split(string(raw), "\n") {
			f := strings.Fields(line)
			if len(f) >= 2 {
				k := strings.TrimSuffix(f[0], ":")
				if v, err := strconv.ParseInt(f[1], 10, 64); err == nil {
					vals[k] = v // kB
				}
			}
		}
		st.MemTotalMB = vals["MemTotal"] / 1024
		avail := vals["MemAvailable"]
		if avail == 0 {
			avail = vals["MemFree"] + vals["Buffers"] + vals["Cached"]
		}
		st.MemAvailMB = avail / 1024
		st.MemUsedMB = max(0, st.MemTotalMB-st.MemAvailMB)
	}
	if raw, err := os.ReadFile("/proc/self/status"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "VmRSS:") {
				f := strings.Fields(line)
				if len(f) >= 2 {
					if kb, err := strconv.ParseFloat(f[1], 64); err == nil {
						st.DaemonRSSMB = kb / 1024.0
					}
				}
				break
			}
		}
	}
	// Detect LAN IP & Default Gateway & utun on Linux/OpenWrt
	if out, err := exec.Command("ip", "-4", "addr", "show", "dev", "br-lan").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "inet ") {
				f := strings.Fields(line)
				if len(f) >= 2 {
					st.LanIP = strings.Split(f[1], "/")[0]
					break
				}
			}
		}
	}
	if out, err := exec.Command("ip", "-4", "route", "show", "default").Output(); err == nil {
		f := strings.Fields(string(out))
		for i := 0; i < len(f)-1; i++ {
			if f[i] == "via" {
				st.Gateway = f[i+1]
				break
			}
		}
	}
	for _, tun := range []string{"utun", "Meta", "tun0", "fishline0"} {
		if _, err := os.Stat("/sys/class/net/" + tun); err == nil {
			st.TunIface = tun
			break
		}
	}
	st.OpenClashMode = uciGet("openclash.config.en_mode")
	if out, err := exec.Command("ps", "w").Output(); err == nil {
		ps := string(out)
		for _, check := range []struct {
			needle, label string
		}{
			{"/etc/openclash/clash", "OpenClash (Mihomo)"},
			{"passwall", "PassWall"},
			{"daed", "dae/daed"},
			{"cloudflared", "Cloudflared"},
			{"dnsmasq", "Dnsmasq"},
		} {
			if strings.Contains(ps, check.needle) {
				st.CoexistApps = append(st.CoexistApps, check.label)
			}
		}
		// Read real VmRSS of running clash/mihomo process for accurate Memory readout.
		for _, line := range strings.Split(ps, "\n") {
			if strings.Contains(line, "/etc/openclash/clash") || strings.Contains(line, "/usr/bin/mihomo") {
				f := strings.Fields(line)
				if len(f) > 0 {
					if raw, err := os.ReadFile("/proc/" + f[0] + "/status"); err == nil {
						for _, sl := range strings.Split(string(raw), "\n") {
							if strings.HasPrefix(sl, "VmRSS:") {
								sf := strings.Fields(sl)
								if len(sf) >= 2 {
									if kb, err := strconv.ParseInt(sf[1], 10, 64); err == nil && kb > 0 {
										st.CoreRSSBytes = kb * 1024
									}
								}
								break
							}
						}
					}
				}
				break
			}
		}
	}
	return st
}
