package profiles

import (
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// Scripts of the Windows profile options. They travel inside the answer
// file (<Extensions><File>) and are written to scriptDir in the specialize
// pass, the way Christoph Schneegans' unattend generator does it.

const scriptDir = `C:\Windows\Setup\Scripts`

// extractCmd writes every <File> of the cached answer file to disk. A
// RunSynchronous path may have at most 259 characters.
const extractCmd = `powershell.exe -NoProfile -Command "$x=[xml](Get-Content -LiteralPath C:\Windows\Panther\unattend.xml -Raw);foreach($f in $x.unattend.Extensions.File){mkdir (Split-Path $f.path) -Force|Out-Null;[IO.File]::WriteAllText($f.path,$f.InnerText)}"`

func psFile(path string) string {
	return `powershell.exe -NoProfile -ExecutionPolicy Bypass -File "` + path + `"`
}

type file struct{ path, body string }

func hasFile(files []file, path string) bool {
	for _, f := range files {
		if f.path == path {
			return true
		}
	}
	return false
}

// psq quotes s for a single-quoted PowerShell string.
func psq(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func regDword(key, name string, value int) string {
	return fmt.Sprintf(`reg.exe add "%s" /v %s /t REG_DWORD /d %d /f | Out-Null`, key, name, value)
}

// scripts returns the files a profile needs (none if it uses no option
// that needs a script).
func (w *Windows) scripts() []file {
	var sys, def, user []string // specialize (HKLM), default user hive, each new user
	if w.PasswordNeverExpires {
		sys = append(sys, "net.exe accounts /maxpwage:UNLIMITED | Out-Null")
	}
	if w.NoAutoBitLocker {
		sys = append(sys, regDword(`HKLM\SYSTEM\CurrentControlSet\Control\BitLocker`, "PreventDeviceEncryption", 1))
	}
	if w.RemoteDesktop {
		sys = append(sys,
			regDword(`HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server`, "fDenyTSConnections", 0),
			`netsh.exe advfirewall firewall set rule group="@FirewallAPI.dll,-28752" new enable=Yes | Out-Null`)
	}
	if w.AllowPSScripts {
		sys = append(sys, `Set-ExecutionPolicy -ExecutionPolicy RemoteSigned -Scope LocalMachine -Force`)
	}
	if w.LongPaths {
		sys = append(sys, regDword(`HKLM\SYSTEM\CurrentControlSet\Control\FileSystem`, "LongPathsEnabled", 1))
	}
	if w.NoEdgeFirstRun {
		sys = append(sys, regDword(`HKLM\SOFTWARE\Policies\Microsoft\Edge`, "HideFirstRunExperience", 1))
	}
	if w.NoWidgets {
		sys = append(sys, regDword(`HKLM\SOFTWARE\Policies\Microsoft\Dsh`, "AllowNewsAndInterests", 0))
	}
	if w.NoSuggestions {
		sys = append(sys, regDword(`HKLM\SOFTWARE\Policies\Microsoft\Windows\CloudContent`, "DisableWindowsConsumerFeatures", 1))
		for _, n := range []string{"ContentDeliveryAllowed", "FeatureManagementEnabled", "OEMPreInstalledAppsEnabled",
			"PreInstalledAppsEnabled", "PreInstalledAppsEverEnabled", "SilentInstalledAppsEnabled", "SoftLandingEnabled",
			"SubscribedContentEnabled", "SubscribedContent-310093Enabled", "SubscribedContent-338387Enabled",
			"SubscribedContent-338388Enabled", "SubscribedContent-338389Enabled", "SubscribedContent-338393Enabled",
			"SubscribedContent-353694Enabled", "SubscribedContent-353696Enabled", "SubscribedContent-353698Enabled",
			"SystemPaneSuggestionsEnabled"} {
			def = append(def, regDword(`HKU\DefaultUser\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager`, n, 0))
		}
	}
	if w.NoBingSearch {
		def = append(def, regDword(`HKU\DefaultUser\Software\Policies\Microsoft\Windows\Explorer`, "DisableSearchBoxSuggestions", 1))
	}
	adv := `HKU\DefaultUser\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`
	if w.ShowFileExt {
		def = append(def, regDword(adv, "HideFileExt", 0))
	}
	if w.TaskbarLeft {
		def = append(def, regDword(adv, "TaskbarAl", 0))
	}
	if w.HideTaskView {
		def = append(def, regDword(adv, "ShowTaskViewButton", 0))
	}
	// Windows resets these two when it creates a profile: set them at the
	// user's first logon.
	if w.LaunchToThisPC {
		user = append(user, `Set-ItemProperty -LiteralPath 'Registry::HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced' -Name LaunchTo -Type DWord -Value 1`)
	}
	if mode, ok := map[string]int{"hide": 0, "icon": 1, "box": 2}[w.TaskbarSearch]; ok {
		user = append(user, fmt.Sprintf(`Set-ItemProperty -LiteralPath 'Registry::HKCU\Software\Microsoft\Windows\CurrentVersion\Search' -Name SearchboxTaskbarMode -Type DWord -Value %d`, mode))
	}
	if w.ClassicMenu {
		user = append(user, `reg.exe add "HKCU\Software\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}\InprocServer32" /ve /f | Out-Null`)
	}

	var files []file
	// apps
	var appx, caps, feats []string
	onedrive := false
	for _, id := range w.RemoveApps {
		app, ok := winApp(id)
		if !ok {
			continue
		}
		for _, st := range app.Steps {
			switch st.Kind {
			case "appx":
				appx = append(appx, psq(st.Name))
			case "capability":
				caps = append(caps, psq(st.Name))
			case "feature":
				feats = append(feats, psq(st.Name))
			case "onedrive":
				onedrive = true
			}
		}
	}
	for _, l := range [][]string{appx, caps, feats} {
		sort.Strings(l)
	}
	if len(appx) > 0 {
		sys = append(sys, "$appx = @("+strings.Join(appx, ",")+")",
			`Get-AppxProvisionedPackage -Online | Where-Object { $appx -contains $_.DisplayName } | ForEach-Object { Write-Output "remove $($_.DisplayName)"; $_ | Remove-AppxProvisionedPackage -AllUsers -Online -ErrorAction Continue | Out-Null }`)
	}
	if len(caps) > 0 {
		sys = append(sys, "$caps = @("+strings.Join(caps, ",")+")",
			`Get-WindowsCapability -Online | Where-Object { $_.State -eq 'Installed' -and $caps -contains ($_.Name -split '~')[0] } | ForEach-Object { Write-Output "remove $($_.Name)"; $_ | Remove-WindowsCapability -Online -ErrorAction Continue | Out-Null }`)
	}
	if len(feats) > 0 {
		sys = append(sys, "$feats = @("+strings.Join(feats, ",")+")",
			`Get-WindowsOptionalFeature -Online | Where-Object { $_.State -eq 'Enabled' -and $feats -contains $_.FeatureName } | ForEach-Object { Write-Output "disable $($_.FeatureName)"; Disable-WindowsOptionalFeature -Online -FeatureName $_.FeatureName -Remove -NoRestart -ErrorAction Continue | Out-Null }`)
	}
	if onedrive {
		def = append(def,
			`Remove-ItemProperty -LiteralPath 'Registry::HKU\DefaultUser\Software\Microsoft\Windows\CurrentVersion\Run' -Name OneDriveSetup -Force -ErrorAction SilentlyContinue`)
		sys = append(sys, `Remove-Item -LiteralPath 'C:\Users\Default\AppData\Roaming\Microsoft\Windows\Start Menu\Programs\OneDrive.lnk' -Force -ErrorAction SilentlyContinue`)
	}
	if f := w.Wifi; f != nil {
		files = append(files, file{scriptDir + `\wifi.xml`, f.profileXML()})
		sys = append(sys, `netsh.exe wlan add profile filename="`+scriptDir+`\wifi.xml" user=all`,
			`Remove-Item -LiteralPath '`+scriptDir+`\wifi.xml' -Force`)
	}
	if w.ScriptUser != "" {
		files = append(files, file{scriptDir + `\user-custom.ps1`, w.ScriptUser})
		user = append(user, `& '`+scriptDir+`\user-custom.ps1'`)
	}
	if len(user) > 0 {
		files = append(files, file{scriptDir + `\user.ps1`, strings.Join(user, "\r\n") + "\r\n"})
		def = append(def, fmt.Sprintf(`reg.exe add "HKU\DefaultUser\Software\Microsoft\Windows\CurrentVersion\RunOnce" /v easypxe /t REG_SZ /d %s /f | Out-Null`,
			psq(`powershell.exe -NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File "`+scriptDir+`\user.ps1"`)))
	}
	if len(def) > 0 {
		sys = append(sys, `reg.exe load 'HKU\DefaultUser' 'C:\Users\Default\NTUSER.DAT' | Out-Null`)
		sys = append(sys, def...)
		sys = append(sys, `[GC]::Collect(); reg.exe unload 'HKU\DefaultUser' | Out-Null`)
	}
	if w.ScriptSystem != "" {
		files = append(files, file{scriptDir + `\system-custom.ps1`, w.ScriptSystem})
		sys = append(sys, `& '`+scriptDir+`\system-custom.ps1'`)
	}
	if len(sys) > 0 {
		body := "# easypxe: runs as SYSTEM in the specialize pass\r\n" +
			"Start-Transcript -LiteralPath '" + scriptDir + "\\specialize.log' -Append | Out-Null\r\n" +
			"$ErrorActionPreference = 'Continue'\r\n" +
			strings.Join(sys, "\r\n") + "\r\nStop-Transcript | Out-Null\r\n"
		files = append(files, file{scriptDir + `\specialize.ps1`, body})
	}
	if w.ScriptFirstLogon != "" {
		files = append(files, file{scriptDir + `\firstlogon.ps1`, w.ScriptFirstLogon})
	}
	return files
}

// profileXML is the WLAN profile for netsh.
func (f *Wifi) profileXML() string {
	auth, enc := "WPA2PSK", "AES"
	switch f.Auth {
	case "wpa3":
		auth = "WPA3SAE"
	case "open":
		auth, enc = "open", "none"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<?xml version="1.0"?>
<WLANProfile xmlns="http://www.microsoft.com/networking/WLAN/profile/v1">
  <name>%s</name>
  <SSIDConfig>
    <SSID><hex>%s</hex><name>%s</name></SSID>
    <nonBroadcast>%t</nonBroadcast>
  </SSIDConfig>
  <connectionType>ESS</connectionType>
  <connectionMode>auto</connectionMode>
  <MSM>
    <security>
      <authEncryption><authentication>%s</authentication><encryption>%s</encryption><useOneX>false</useOneX></authEncryption>
`, x(f.SSID), strings.ToUpper(hex.EncodeToString([]byte(f.SSID))), x(f.SSID), f.Hidden, auth, enc)
	if f.Auth != "open" {
		fmt.Fprintf(&b, "      <sharedKey><keyType>passPhrase</keyType><protected>false</protected><keyMaterial>%s</keyMaterial></sharedKey>\n", x(f.Password))
	}
	b.WriteString("    </security>\n  </MSM>\n</WLANProfile>\n")
	return b.String()
}
