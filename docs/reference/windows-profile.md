# Windows profile

Every option of a Windows profile, what it does and where it ends up. The
answer file structure is explained in [Windows installs](/how-it-works/windows).
**Default** is the value of a new profile.

## Language and region

| Option | Default | Effect |
|---|---|---|
| **Display language** | language of the image | `UILanguage` in windowsPE and oobeSystem. 38 languages; the image must contain the language (a multi-language ISO or a language pack), else Setup uses the image's own. "Language of the image" takes the default language of the chosen edition. |
| **Locale** | `de-CH` | `SystemLocale` and `UserLocale`: formats for date, time, numbers and currency, and the home location. 174 locales. Choosing a locale also selects its usual keyboard. |
| **Keyboard** | Swiss German (`00000807`) | `InputLocale`, written as locale ID and layout, for example `0807:00000807`. 215 layouts. |
| **Time zone** | W. Europe Standard Time | `TimeZone` in specialize and oobeSystem. 144 Windows time zones. |

## Setup

| Option | Default | Effect |
|---|---|---|
| **Product key** | generic key of the edition | **Generic key (KMS client key)**: Microsoft's published KMS client setup key for the edition's EditionID (Pro, Pro N, Pro for Workstations, Education, Enterprise, Enterprise LTSC, Home, ...). Setup runs without a key prompt; Windows activates against your KMS server or with a key entered later. **No key**: no `ProductKey` element; a key in the firmware (OEM PCs) is used, or Setup asks. **Own key**: your key, format `XXXXX-XXXXX-XXXXX-XXXXX-XXXXX`. |
| **Wipe disk 0 and partition it automatically** | on | `DiskConfiguration` that wipes disk 0 and creates the partitions for UEFI or BIOS (see [Windows installs](/how-it-works/windows#windowspe)). Off: Setup asks where to install. |
| **Recovery partition** | none | A Windows RE partition of 500 to 4'096 MB (UEFI: before the EFI partition; BIOS: after the system partition), so "Reset this PC" and the recovery tools work without the install media. |
| **Skip the Windows 11 hardware check** | on | `LabConfig` registry keys in Windows PE: TPM, Secure Boot, CPU, RAM and storage checks are skipped. With OOBE skipped, also `BypassNRO` (no network or Microsoft account needed). |
| **Skip the first-start questions (OOBE), no Microsoft account** | on | `OOBE` element: EULA, OEM registration, online account and wireless pages hidden, privacy settings answered (`ProtectYourPC` 3). Needs a local administrator. |
| **Computer name** | prefix and random suffix | **Prefix and random suffix**: `PREFIX-XXXXX`, at most 15 characters (the suffix has up to 6 characters). Without a prefix Windows picks a name (`DESKTOP-…`). **Prefix and serial number**: `PREFIX-SERIAL` from the PC's firmware, letters and digits only, uppercase, at most 15 characters (the end of the serial is kept). PCs without a serial get a random name. Prefix: 1 to 9 letters, digits or dashes, not only digits. |

## Account

| Option | Default | Effect |
|---|---|---|
| **User name** | `localadmin` | A local account in the Administrators group (`LocalAccounts`). 1 to 20 letters, digits, `.`, `_`, `-`; not a built-in account (Administrator, Guest, ...). Required when OOBE is skipped. |
| **Password** | | The account's password, in plain text in the answer file (Windows Setup requires it). Required, at most 127 characters. |
| **Passwords of local accounts never expire** | on | `net accounts /maxpwage:UNLIMITED` in specialize. |
| **Log on automatically once after the install** | on | `AutoLogon` with `LogonCount` 1, so the first-logon commands and the report run right after the install. |
| **Report to easypxe when the install is finished** | on | The last first-logon command posts the computer name to `/report`. Needed for the dashboard's **Finished** step and for **Boot from disk after a successful install**. |
| **Commands at the first logon** | | `FirstLogonCommands`, in order, as the administrator. One command per line, up to 50 commands of up to 1'024 characters. Run before `firstlogon.ps1` and the report. |

## System

All of these run as SYSTEM in `specialize.ps1`.

| Option | Default | Sets |
|---|---|---|
| **No automatic device encryption (BitLocker)** | off | `HKLM\SYSTEM\CurrentControlSet\Control\BitLocker` `PreventDeviceEncryption` = 1. Windows 11 24H2 otherwise encrypts the disk on many PCs when a Microsoft account signs in. |
| **Allow Remote Desktop (opens the firewall)** | off | `HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server` `fDenyTSConnections` = 0, and the "Remote Desktop" firewall rule group enabled. Pro, Education and Enterprise only. |
| **Allow PowerShell scripts (RemoteSigned)** | off | `Set-ExecutionPolicy RemoteSigned -Scope LocalMachine` |
| **Allow paths longer than 260 characters** | off | `HKLM\SYSTEM\CurrentControlSet\Control\FileSystem` `LongPathsEnabled` = 1 |
| **Edge without its welcome pages** | on | `HKLM\SOFTWARE\Policies\Microsoft\Edge` `HideFirstRunExperience` = 1 |
| **No widgets (news and interests)** | off | `HKLM\SOFTWARE\Policies\Microsoft\Dsh` `AllowNewsAndInterests` = 0 |
| **No suggested apps, tips and ads** | on | `HKLM\SOFTWARE\Policies\Microsoft\Windows\CloudContent` `DisableWindowsConsumerFeatures` = 1, and 17 `ContentDeliveryManager` values (suggestions, pre-installed and silently installed apps, tips) = 0 in the default user profile |
| **Start menu search without web results** | off | `Software\Policies\Microsoft\Windows\Explorer` `DisableSearchBoxSuggestions` = 1 in the default user profile |

## Desktop and Explorer

These apply to every new user. Settings Windows keeps are written into the
default user profile (`C:\Users\Default\NTUSER.DAT`) in specialize; the
three marked *at logon* are reset by Windows when it creates a profile, so
`user.ps1` sets them at each user's first logon.

| Option | Default | Sets (in `HKCU\Software\Microsoft\Windows\CurrentVersion\…`) |
|---|---|---|
| **Show file name extensions** | on | `Explorer\Advanced` `HideFileExt` = 0 |
| **Explorer opens "This PC"** | off | `Explorer\Advanced` `LaunchTo` = 1 (*at logon*) |
| **Windows 11: Start button on the left** | off | `Explorer\Advanced` `TaskbarAl` = 0 |
| **Hide the Task View button** | off | `Explorer\Advanced` `ShowTaskViewButton` = 0 |
| **Windows 11: full context menu (as in Windows 10)** | off | an empty `InprocServer32` under `HKCU\Software\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}` (*at logon*) |
| **Search on the taskbar** | Windows default | `Search` `SearchboxTaskbarMode`: hidden = 0, icon only = 1, search box = 2 (*at logon*) |

## Remove apps

Selected apps and features are removed for all users in specialize, before
anyone logs on, so they never appear:

- **Appx packages**: `Remove-AppxProvisionedPackage -AllUsers` for every
  provisioned package with a matching name.
- **Capabilities** (features on demand such as Internet Explorer,
  WordPad, Steps Recorder): `Remove-WindowsCapability` if installed.
- **Optional features** (Recall, PowerShell 2.0, Media Features, ...):
  `Disable-WindowsOptionalFeature -Remove` if enabled.
- **OneDrive**: the per-user setup is removed from the default profile's
  `Run` key, and the Start menu shortcut is deleted.

Apps an edition does not have are skipped. Each removal is logged in
`C:\Windows\Setup\Scripts\specialize.log`. The 60 apps, with the ID the
API uses:

| ID | App | Removed as |
|---|---|---|
| `3d-viewer` | 3D Viewer | Appx package `Microsoft.Microsoft3DViewer` |
| `bing-search` | Bing Search | Appx package `Microsoft.BingSearch` |
| `calculator` | Calculator | Appx package `Microsoft.WindowsCalculator` |
| `camera` | Camera | Appx package `Microsoft.WindowsCamera` |
| `clipchamp` | Clipchamp | Appx package `Clipchamp.Clipchamp` |
| `clock` | Clock | Appx package `Microsoft.WindowsAlarms` |
| `copilot` | Copilot | Appx package `Microsoft.Copilot` |
| `cortana` | Cortana | Appx package `Microsoft.549981C3F5F10` |
| `dev-home` | Dev Home | Appx package `Microsoft.Windows.DevHome` |
| `facial-recognition-windows-hello` | Facial recognition (Windows Hello) | capability `Hello.Face.18967`, capability `Hello.Face.Migration.18967`, capability `Hello.Face.20134` |
| `family` | Family | Appx package `MicrosoftCorporationII.MicrosoftFamily` |
| `feedback-hub` | Feedback Hub | Appx package `Microsoft.WindowsFeedbackHub` |
| `game-assist` | Game Assist | Appx package `Microsoft.Edge.GameAssist` |
| `get-help` | Get Help | Appx package `Microsoft.GetHelp` |
| `handwriting-all-languages` | Handwriting (all languages) | capability `Language.Handwriting` |
| `internet-explorer` | Internet Explorer | capability `Browser.InternetExplorer` |
| `mail-and-calendar` | Mail and Calendar | Appx package `microsoft.windowscommunicationsapps` |
| `maps` | Maps | Appx package `Microsoft.WindowsMaps` |
| `math-input-panel` | Math Input Panel | capability `MathRecognizer` |
| `media-features` | Media Features | optional feature `MediaPlayback` |
| `microsoft-store` | Microsoft Store | Appx package `Microsoft.WindowsStore`, Appx package `Microsoft.StorePurchaseApp` |
| `mixed-reality` | Mixed Reality | Appx package `Microsoft.MixedReality.Portal` |
| `movies-tv` | Movies & TV | Appx package `Microsoft.ZuneVideo` |
| `news` | News | Appx package `Microsoft.BingNews` |
| `notepad-classic` | Notepad (classic) | capability `Microsoft.Windows.Notepad`, capability `Microsoft.Windows.Notepad.System` |
| `notepad-modern` | Notepad (modern) | Appx package `Microsoft.WindowsNotepad` |
| `office-365` | Office 365 | Appx package `Microsoft.MicrosoftOfficeHub` |
| `onedrive` | OneDrive | OneDrive setup |
| `onenote` | OneNote | Appx package `Microsoft.Office.OneNote` |
| `onesync` | OneSync | capability `OneCoreUAP.OneSync` |
| `openssh-client` | OpenSSH Client | capability `OpenSSH.Client` |
| `outlook-for-windows` | Outlook for Windows | Appx package `Microsoft.OutlookForWindows` |
| `paint` | Paint | capability `Microsoft.Windows.MSPaint`, Appx package `Microsoft.Paint` |
| `paint-3d` | Paint 3D | Appx package `Microsoft.MSPaint` |
| `people` | People | Appx package `Microsoft.People` |
| `photos` | Photos | Appx package `Microsoft.Windows.Photos` |
| `power-automate` | Power Automate | Appx package `Microsoft.PowerAutomateDesktop` |
| `powershell-2-0` | PowerShell 2.0 | optional feature `MicrosoftWindowsPowerShellV2Root` |
| `powershell-ise` | PowerShell ISE | capability `Microsoft.Windows.PowerShell.ISE` |
| `quick-assist` | Quick Assist | capability `App.Support.QuickAssist`, Appx package `MicrosoftCorporationII.QuickAssist` |
| `recall` | Recall | optional feature `Recall` |
| `remote-desktop-client` | Remote Desktop Client | optional feature `Microsoft-RemoteDesktopConnection` |
| `skype` | Skype | Appx package `Microsoft.SkypeApp` |
| `snipping-tool` | Snipping Tool | Appx package `Microsoft.ScreenSketch`, optional feature `Microsoft-SnippingTool`, capability `Microsoft.Windows.SnippingTool` |
| `solitaire-collection` | Solitaire Collection | Appx package `Microsoft.MicrosoftSolitaireCollection` |
| `speech-all-languages` | Speech (all languages) | capability `Language.Speech`, capability `Language.TextToSpeech` |
| `steps-recorder` | Steps Recorder | capability `App.StepsRecorder` |
| `sticky-notes` | Sticky Notes | Appx package `Microsoft.MicrosoftStickyNotes` |
| `teams` | Teams | Appx package `MicrosoftTeams`, Appx package `MSTeams` |
| `tips` | Tips | Appx package `Microsoft.Getstarted` |
| `to-do` | To Do | Appx package `Microsoft.Todos` |
| `voice-recorder` | Voice Recorder | Appx package `Microsoft.WindowsSoundRecorder` |
| `wallet` | Wallet | Appx package `Microsoft.Wallet` |
| `weather` | Weather | Appx package `Microsoft.BingWeather` |
| `windows-media-player-classic` | Windows Media Player (classic) | capability `Media.WindowsMediaPlayer` |
| `windows-media-player-modern` | Windows Media Player (modern) | Appx package `Microsoft.ZuneMusic` |
| `windows-terminal` | Windows Terminal | Appx package `Microsoft.WindowsTerminal` |
| `wordpad` | WordPad | capability `Microsoft.Windows.WordPad` |
| `xbox-apps` | Xbox Apps | Appx package `Microsoft.Xbox.TCUI`, Appx package `Microsoft.XboxApp`, Appx package `Microsoft.XboxGameOverlay`, Appx package `Microsoft.XboxGamingOverlay`, Appx package `Microsoft.XboxIdentityProvider`, Appx package `Microsoft.XboxSpeechToTextOverlay`, Appx package `Microsoft.GamingApp` |
| `your-phone-phone-link` | Your Phone / Phone Link | Appx package `Microsoft.YourPhone` |

## Wi-Fi

| Option | Effect |
|---|---|
| **Add a Wi-Fi network** | A WLAN profile (`wifi.xml`) is imported with `netsh wlan add profile user=all` in specialize and deleted afterwards. Windows connects automatically once the PC has a Wi-Fi adapter with a driver. |
| **Network name (SSID)** | 1 to 32 characters |
| **Security** | WPA2-Personal (AES), WPA3-Personal (SAE), or open |
| **Password** | 8 to 63 characters (WPA2, WPA3); stored in the answer file in plain text |
| **Hidden network** | connect even if the network does not broadcast its name |

## PowerShell scripts

Each script can be up to 64 KB and runs with `-ExecutionPolicy Bypass`.

| Script | Runs | As | Notes |
|---|---|---|---|
| **During setup (as SYSTEM)** | specialize pass, at the end of `specialize.ps1` | SYSTEM | Before the first logon. No user profile, no mapped drives; the network may not be up yet. Output goes to `specialize.log`. Good for machine settings, registry, removing more software. |
| **At the first logon** | `FirstLogonCommands`, after the commands above | the local administrator | Needs automatic logon to run right after the install. Good for installing software that needs a user session. |
| **At the first logon of every user** | `RunOnce` of each new profile | that user | Runs once per user, hidden. Good for `HKCU` settings. |

All files live in `C:\Windows\Setup\Scripts` on the installed PC.

## Expert: own answer file

**Own autounattend.xml** replaces the whole form (the other options are
ignored). It must be valid XML, up to 256 KB. Placeholders:
<code v-pre>{{easypxe}}</code> (boot server URL) and <code v-pre>{{computername}}</code>
(the generated name). `install.cmd` and the Windows 11 bypass still come
from the profile.

## Lists and credits

The lists of languages, locales, keyboards, time zones and removable apps,
and the technique of embedding scripts in the answer file, come from
Christoph Schneegans' [unattend generator](https://github.com/cschneegans/unattend-generator)
(MIT licence, see `THIRD_PARTY.md`).
