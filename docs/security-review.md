# Security review

Sona's security design: the trust boundaries, the controls for each component that handles untrusted input, the tests that keep them in place, and the weaknesses found in Sona's own code.

- Report a vulnerability: [SECURITY.md](../SECURITY.md).
- CI, secrets and the release bot: [maintainers/ci-and-secrets.md](maintainers/ci-and-secrets.md).
- How the pieces fit: [architecture.md](architecture.md) and [auth.md](auth.md).

## Security model at a glance

Each row is a trust boundary. The sections below give the detail.

| Boundary | Trusted with | Main control |
| --- | --- | --- |
| UI process | The user's session, settings and tokens; drawing text | Text from Apple, lyrics services and TuneIn is drawn as plain text, never markup or code. Artwork decodes only as JPEG or PNG. Settings import cannot set local keys |
| CDM host child, Linux | Running Google's closed CDM on Apple's encrypted media, nothing else | Own user, network and mount namespaces, Landlock, seccomp, scrubbed environment ("Linux sandbox"). No sandbox, no CDM |
| CDM host child, macOS | The same | Seatbelt profile: no network, no writes outside temporary folders, Sona's folder and keychain out of reach. Fails open ("macOS sandbox") |
| CDM host child, Windows | The same | AppContainer with no capabilities inside a job object. No sandbox, no CDM ("Windows sandbox") |
| Preview host child (the Replay reel's sound) | Decoding Apple's clear 30-second previews, nothing else | The same executable, sandbox and pipe as the CDM host, in clear mode: no CDM, no network. The parent downloads the clip from the URL Apple's catalogue names (not host-allow-listed, at most 16 MiB). One at most, only while a reel sounds |
| Add-ons, native | Their own folder, a private data folder, what the user approved | OS sandbox on every platform; where it can't be set up the add-on does not run ("Native add-ons") |
| Add-ons, WebAssembly | A third party's module inside Sona's process, with the user's grant | No ambient authority: data folder only, no network, no process; memory and CPU capped. The runtime itself is the exposure ("WebAssembly add-ons") |
| Add-ons, Sona's own | Sona's signed code run as `sona --addon <id>` | Registered in code, never from a folder; only filtered listens are sent ("Sona's own add-ons") |
| Item inspector | The user's own item data, shown to the user | Off by default; reads Go's caches, never Apple; every text redacted ("The item inspector") |
| Network fetches | Fixed `https` hosts per feature | Host allow-lists checked on every redirect (at most 5), size caps, timeouts, no cookies or Apple credentials where none are needed |
| Local files and settings | The user's own data | Imported settings cannot name a library or a local key. The child cannot read or write Sona's folders. Files are written atomically |
| Secrets and tokens | The keyring, with a 0600 file fallback | Tokens never reach URLs, errors or logs. Build credentials and listening data are redacted from logs and bundles ("Diagnostics bundle"). Secret scanning guards the repository |
| Loopback sign-in server | Apple's sign-in redirect on `127.0.0.1` | Owner uid, single-use start links, a cookie and a per-attempt state ("Loopback sign-in") |
| Other local users | Nothing | Socket and pipe ownership checks ("Discord IPC sockets"); the loopback checks above |
| Third-party services | Apple, Google, Mozilla, Musixmatch, LRCLIB, NetEase, TuneIn | Trusted for what their text says, not for code. The Widevine package needs two Google signatures. Lyrics sources can be switched off |

## Components

Each component lists what it does, the threats, the controls, the tests and the residual risks.

### Widevine CDM downloader

**What it does.** Sona downloads the Widevine CDM itself (`internal/playback/cdm`), with no prompt, once the network opens after the first paint, and checks daily.

- Browser and system copies are never used. No setting, environment variable or flag names a library.
- The CDM is never bundled, redistributed or patched.

**Threats.** A network or mirror attacker gets Sona to install and `dlopen` a library that is not Google's genuine CDM.

**Controls.**

| Stage | Rule |
| --- | --- |
| Manifest (`manifest.go`) | Version, size, SHA-512 and URLs come from Mozilla's Firefox GMP manifest for Widevine, fetched from two pinned URLs in order: the GitHub mirror (`raw.githubusercontent.com/mozilla-firefox/firefox/…`) then `hg.mozilla.org/mozilla-central/raw-file/default/…`. Only `raw.githubusercontent.com`, `hg.mozilla.org` and `hg-edge.mozilla.org` are allowed, redirects included. At most 1 MiB. `hashFunction` must be `sha512` with 64-byte hashes; the version must match `^[0-9]{1,6}(\.[0-9]{1,6}){1,3}$` (it names a directory); `alias` is followed at most 3 hops; no platform entry is `unsupported_platform`; size 1 byte to 64 MiB |
| Package hosts (`manifest.go`, `download.go`) | Only `https`, no user info, default port, on `edgedl.me.gvt1.com`, `www.google.com` or `dl.google.com`; other URLs are dropped (none left: `untrusted_url`). Every redirect is checked against the same list (at most 5) |
| Download (`download.go`) | Streams to a temp file in the install directory, at most the manifest's size plus one byte; a larger `Content-Length` is `too_large`. 60 s without data cancels. Size and SHA-512 must match (`hash_mismatch`) |
| CRX3 (`crx3.go`), as Chromium's `crx_verifier.cc` | Hand-parsed header (magic `Cr24`, version 3, header at most 256 KiB, at most 16 proofs). A header containing a ZIP end-of-central-directory token is refused. The signed CRX ID must be `oimompecagnajdejgnnjijobebaeigek`. Needs a proof by the Widevine component key and one by Google's publisher key; every RSA and ECDSA proof must verify (SHA-256 over `CRX3 SignedData\x00`, the header length and bytes, the archive) or `signature_invalid` |
| Extraction (`extract.go`, `binfmt.go`) | Only the platform's library, its `.sig` (macOS, Windows) and root `manifest.json`, each under a fixed name. Refused: unsafe names anywhere, a duplicate wanted entry, a non-regular entry, more than 64 entries, an entry over its limit (64 MiB library, 64 KiB others, enforced on bytes read), a bad CRC. The component manifest must name `WidevineCdm` at the manifest's version. The library's format must match the platform (ELF `.so`, Mach-O dylib, PE DLL, right CPU) |
| Install (`install.go`, `store.go`, `lock_*.go`) | `<data>/widevine/<version>/<platform>/`, staged then renamed; `current.json` replaced by atomic rename; no symlinks. A cross-process lock serialises installs. Never a downgrade: a manifest not newer than the current version changes nothing. Old versions are pruned; a new version applies to the next host only |
| Load check | A new version must load in a sandboxed probe child that loads the CDM and nothing else (`cdmhost.LoadCheck`, 1 min). A load failure (`cdm.ErrNotLoadable`) deletes the version, and records it as rejected when a working one exists. A check that cannot finish proves nothing: the verified files stay `pending` in `current.json` with their library's SHA-256 and are re-checked next time if they still match |
| Repair (`store.repair`) | `current.json` records each kept library's SHA-256. A missing or mismatching library drops that version (falling back to an intact previous one, else none) and downloads it again, without rejecting it. Runs at manager start, every update check, `Ensure`, and when a host fails to load the CDM (which then does not count towards rollback) |
| Rollback | After 3 consecutive failed host starts with the current version, the previous one becomes current and the failed one is removed and rejected. Hosts using the override are not counted |
| Sandbox (`cdmhost/host.go`, `sandbox_fs_linux.go`) | The parent passes the CDM directory (`SONA_CDMHOST_CDM_DIR`); the child bind-mounts it read-only wherever it lies, so code in the CDM cannot replace the library or `current.json` |

**Tests.**

- `internal/playback/cdm`: `manifest_test.go`, `crx3_test.go`, `extract_test.go`, `install_test.go`, `manager_test.go` against fixture packages signed with test keys; `live_test.go` against the real manifest and package.
- `internal/playback/cdmhost` `TestLoadCheck*`: the check never starts GStreamer; a broken library is `ErrNotLoadable`, running out of time is not.

**Residual risks.**

- Sona trusts Mozilla's manifest for which version to fetch and Google's two keys for what is genuine.
- A compromised manifest can withhold updates, point at an unsupported or (on first install) older platform entry, or make every check fail. It cannot make Sona install anything not signed by both Google keys and served from Google's hosts.
- Where the playback sandbox is unavailable the load check is skipped (logged) and the host refuses to load the CDM anyway.
- The CDM stays Google's closed code in the sandboxed child.

### Linux sandbox

**What it does.** The parent starts the CDM host child confined (`internal/playback/cdmhost/sandbox_linux.go`, `sandbox_fs_linux.go`, `host.go`).

**Threats.** Code in the CDM leaves the sandbox or steals data through the environment (`DBUS_SESSION_BUS_ADDRESS`), path Unix sockets (session and system bus, resolved, agents, X11; for example D-Bus `StartTransientUnit`), the home directory, the user's terminals (`TIOCSTI`, escape sequences), or the parent (`/proc/<pid>/mem`, `environ`, `ptrace`).

**Controls.**

| Layer | What it does |
| --- | --- |
| Environment | `childEnv` drops `DBUS_*`, `DISPLAY`, `WAYLAND_*`, `XAUTHORITY`, `SSH_*`, `GPG_*`, `GNOME_KEYRING*`, `AT_SPI_*`, `KRB5*`, `SESSION_MANAGER` and anything named like a credential (`TOKEN`, `SECRET`, `PASSW`, `CREDENTIAL`, `COOKIE`, `API_KEY`, `PRIVATE_KEY`, `AUTH`). The child starts in `/` |
| Session | `Setsid` on every spawn path: no controlling terminal, `open("/dev/tty")` is `ENXIO` |
| Namespaces and view | New user, network and mount namespaces. The first stage (ambient `CAP_SYS_ADMIN` in its own user namespace only) makes `/run`, `/tmp`, `/var/tmp`, `$XDG_RUNTIME_DIR` empty tmpfs and `/dev/pts` an empty read-only tmpfs; binds back only the PipeWire socket (or PulseAudio's) and the program's own files (`APPDIR`, the executable's folder, `LD_LIBRARY_PATH`, GStreamer plugin paths, the CDM's folder); makes home recursively read-only; hides Sona's config and state, `~/.ssh`, `~/.gnupg`, `~/.password-store` and the keyrings under empty read-only tmpfs |
| Landlock (with or without namespaces, at the kernel's ABI) | No writes outside `/dev/null`, `/dev/shm`, `/dev/snd` and the private `/tmp`. No device ioctls outside those (ABI 5), so no `TIOCSTI`. No TCP or UDP. `connect()` to path Unix sockets only for the audio socket (ABI 9). Abstract Unix sockets and signals scoped to the sandbox (ABI 6). Landlock's ptrace rule denies `/proc/<pid>/{mem,environ}` of processes outside |
| Two-stage start | The first stage restricts its own thread, then re-executes `/proc/self/exe`: the second stage has no capabilities, `no_new_privs`, and every thread inside the Landlock domain. It refreshes GStreamer's registry first |
| Seccomp (second stage, TSYNC) | `socket`/`socketpair` only for `AF_UNIX`. EPERM for `ptrace`, `process_vm_readv/writev`, `pidfd_getfd`, `kcmp`, `io_uring_*`, `bpf`, `perf_event_open`, `userfaultfd`, keyring calls, `unshare`, `setns`, the mount calls and `clone` with namespace flags. `clone3` is ENOSYS. The child checks that `AF_INET`, `AF_INET6` and `AF_NETLINK` are refused |
| AppArmor (`.deb`, `.rpm`) | Ubuntu 23.10+ (`kernel.apparmor_restrict_unprivileged_userns=1`) gives an unconfined program's user namespace no capabilities, so the first stage cannot build its view. `build/linux/apparmor/sona` (`profile sona /usr/bin/sona flags=(unconfined)` with `userns,`, installed as `/etc/apparmor.d/sona`, a conffile; `/etc/apparmor.d/local/sona` is included) lets the installed binary create namespaces with capabilities and mediates nothing else. `postinstall.sh` loads it, `preremove.sh` unloads it on removal. The Arch package does not ship it (no Arch kernel has the restriction); an AppImage cannot (its mount point changes, and a profile matching that path would let any file there create namespaces) |

**Reduced modes.**

| Mode | What is missing | Reported |
| --- | --- | --- |
| No unprivileged user namespaces (Flatpak, disabled by policy) | No private filesystem view; Landlock and seccomp only | Diagnostics |
| Ubuntu restriction without the profile (AppImage, binary outside `/usr/bin/sona`) | Keeps its network namespace but no private view ("make mounts private: permission denied") | Diagnostics |
| Landlock below ABI 9 (every Ubuntu 24.04 kernel) and no private view | Nothing refuses `connect()` to path Unix sockets: the child can reach the session bus (seccomp cannot close it: it sees the address pointer, not the path) | `Sandbox.ReachesSockets`, gap `sockets`: "It can connect to your session bus and other Unix sockets", with the fix |
| No seccomp | The CDM is not loaded (`ErrSandbox`) | Diagnostics "Blocked" |

The CDM still loads in the first three (the load gate needs only seccomp and the network refusal) so playback keeps working. Refusing there would end full-song playback for every Ubuntu AppImage user; the `.deb`, the `.rpm`, a kernel with Landlock ABI 9 or a namespace policy that allows Sona's binary close the gap.

**The CDM is loaded only under the seccomp filter and a refused network.** `server.open` refuses unless `Sandbox.Seccomp && Sandbox.InetDenied` (`Sandbox.loadsCDM`): `cdmhost.ErrSandbox`, reply code `sandbox`, `DiagPlayback.CDMBlocked`. Library uploads (no CDM) still play.

**Not done on purpose.**

- `PR_SET_DUMPABLE=0` is not set in the parent: a non-dumpable process fails every xdg-desktop-portal call (Settings, the file chooser). The child cannot trace the parent anyway.
- Realtime scheduling: PipeWire's module-rt needs D-Bus for RTKit, so the child reports its audio threads over the pipe and the parent asks RTKit (or the Realtime portal) for them (`docs/architecture.md`, "Realtime priority"). The seccomp filter is unchanged.

**Tests.**

- `TestSandboxConfinesChild` runs a probe child in the real sandbox (`namespaces` subtest, and `landlock only` for the fallback): no connect to the session bus, system bus, resolved or test sockets in `$XDG_RUNTIME_DIR` and `/tmp`, nor to an abstract socket; no write under `$HOME`; no `AF_INET`/`AF_INET6`/`AF_NETLINK`; no read of the parent's `/proc/<pid>/environ`, no `process_vm_readv`; no `/dev/tty` or pty slave; the PipeWire socket is reachable.
- `TestSandboxGapsReportReachableSockets` (`ReachesSockets` and the `sockets` gap for each mount namespace and Landlock ABI 0, 4, 8, 9), `TestSandboxRows`, `TestChildEnvDropsSessionAndSecrets`, `TestChildCannotOpenInetSockets`, `TestSandboxFallsBackWithoutNamespaces`, `TestCDMRefusedWithoutSeccomp`.
- Realtime: `TestThreadReportRaisesChildThreads`, `TestAudioThreadsBounded` (8 threads, each once), `TestRaise`, `TestBusBroker`.
- Tests that need namespaces skip, with the reason, only where the system refuses them (EPERM/EACCES creating or changing namespaces). CI lifts Ubuntu's restriction and sets `SONA_CDMHOST_REQUIRE_NAMESPACES=1`, so there a skip fails.
- The DRM regression (`go run ./cmd/playspike -seek 90`) prints the sandbox it got (kind, namespaces, Landlock ABI, seccomp, `inet_denied`, reason) and plays a full track inside it.

**Residual risks.**

- The PipeWire (or PulseAudio) socket stays reachable because output needs it; the audio server is trusted (PulseAudio would also accept `load-module`).
- Home files outside the hidden directories stay readable. Read data has no way out: no network, no bus, no writes outside `/dev/null`, `/dev/shm`, `/dev/snd`. The only other channel is the pipe to the parent: CDM messages (to Apple's licence server), music video pictures, three loudness numbers per 20 ms ("Band levels of what plays") and, from a clear host, one per 100 ms of a preview ("Preview contours").
- A compromised child can get up to 8 of its own threads realtime (`SCHED_RR` at RTKit's `MaxRealtimePriority`). Only threads under `/proc/<child>/task` are requested, each once; the parent first lowers the child's `RLIMIT_RTTIME` to RTKit's `RTTimeUSecMax` (200 ms), which it cannot raise again, so a realtime thread that runs that long without blocking is killed. RTKit's watchdog also demotes starving realtime threads. Without RTKit or the portal the audio threads run at normal priority (Diagnostics → Audio priority).
- Kernels without Landlock: seccomp only, so path sockets and home writes are reachable. In every mode `/proc/<pid>/mem` and `environ` of other same-user processes are guarded only by Yama and ordinary ptrace rules.
- Without a private view and below Landlock ABI 9 the session bus is reachable, which returns the `StartTransientUnit` impact. This is the state of an AppImage on Ubuntu 23.10+, any install whose AppArmor profile is not loaded or does not match the binary path, Flatpak (whose bus proxy limits what the bus offers), and any system with neither user namespaces nor ABI 9.

### macOS sandbox

**What it does.** The CDM host child runs under Seatbelt through `/usr/bin/sandbox-exec -p <profile> <sona>` (`internal/playback/cdmhost/seatbelt.go` writes the profile, `sandbox_darwin.go` applies it). The profile starts from `(allow default)` and removes what the child never needs; later rules win, so each exception follows its rule.

| Area | Linux | macOS (Seatbelt) |
| --- | --- | --- |
| Network | Own network namespace; seccomp refuses inet sockets; Landlock: no TCP/UDP | `(deny network*)`: no TCP, UDP or Unix-socket connect, bind or listen (Core Audio uses Mach IPC) |
| Session services | Bus sockets gone; only the audio socket allowed | The keychain's Mach services are denied (`com.apple.SecurityServer`, `com.apple.securityd`, `com.apple.securityd.xpc`, `com.apple.security.agent`, `com.apple.security.authhost`): the child is Sona's own executable, which Sona's keychain items trust. Other Mach services stay reachable (Core Audio needs `coreaudiod`) |
| File writes | `/dev/null`, `/dev/shm`, `/dev/snd`, private `/tmp`; home read-only | `/dev` except the terminals (`tty`, `ttys*`, `pty*`, `console`: no write or ioctl), `/private/tmp`, `/private/var/tmp`, `/private/var/folders` (`$TMPDIR`), GStreamer's registry cache (`$XDG_CACHE_HOME`/`~/.cache/gstreamer-1.0` or `$GST_REGISTRY_1_0`'s folder) |
| Hidden files | Sona's config and state, `~/.ssh`, `~/.gnupg`, `~/.password-store`, keyrings; the CDM folder bound back read-only | Sona's folder (`~/Library/Application Support/Sona`), `~/Library/Keychains`, `~/.ssh`, `~/.gnupg`, `~/.password-store`: neither read nor written. Exception: the CDM folder (`<data>/widevine/<version>/mac_arm64`, from `SONA_CDMHOST_CDM_DIR`), read-only, plus the metadata of the folders above it |
| Terminals | New session; `/dev/pts` covered; Landlock refuses device ioctls | New session (`Setsid`); the profile denies write and ioctl on the terminal devices |
| Other processes | seccomp denies `ptrace`/`process_vm_*`; Landlock ptrace scope | Not restricted by the profile; macOS's own rules apply (no `task_for_pid` without entitlements) |
| Environment | `childEnv` | The same `childEnv` |
| Self-check | Child tries `socket(AF_INET…)` (`InetDenied`) | UDP `connect()` to `127.0.0.1:9` (sends nothing) and a listing of `~/Library/Keychains` must both fail with `EPERM`/`EACCES` (`InetDenied`, `SecretsHidden`) |
| No sandbox | The CDM is not loaded (`ErrSandbox`) | The child runs unconfined and **still loads the CDM**; Diagnostics says "Not sandboxed" with the reason |

The sandbox is chosen once per process on the first host start (`seatbeltChoice`). It is not used when `SONA_SEATBELT=0` is set (a development switch), `/usr/bin/sandbox-exec` is missing, or it refuses the profile (a probe runs `/usr/bin/true` under it). `playspike` prints the outcome and Diagnostics shows "Sandboxed by macOS" or "Not sandboxed" and why.

**Rule: macOS fails open.** `sandbox-exec` is deprecated though it still ships (Chromium's macOS sandbox uses the same engine). A user must not lose playback if a macOS update removes it.

**Tests.**

- Type-checked from Linux (`go run ./cmd/typecheck -os darwin -arch arm64 ./...`); the profile text and the decision are unit-tested there (`TestSeatbeltProfile`, `TestSeatbeltChoice`).
- `TestSeatbeltConfinesChild` (macOS only) starts a real child and probe under the profile: no TCP connect, no write to the home folder, no listing of the keychain folder, temporary files allowed. It runs in `ci.yml`'s "macOS build and test" job (`docs/maintainers/ci-workflows.md`, "What runs when").

**Residual risks.**

- Home files outside the hidden ones stay readable (as on Linux). Mach services other than the keychain's stay reachable.
- The CDM is Google's downloaded, verified library, loaded unmodified; macOS's library validation does not apply to an unsigned host.
- A hand run on a real Mac is the check for: Seatbelt's "later rule wins" for the write exceptions and the CDM folder inside Sona's hidden folder; Core Audio, GStreamer's registry and the CDM working under the profile; the CDM needing none of the denied Mach services.

### Windows sandbox

**What it does.** The CDM host child runs in an **AppContainer** (the OS's sandbox for processes that must touch neither the user's files nor the network) inside a **job object**.

- `internal/appcontainer` makes the profile, grants its SID the folders and starts the process; `internal/playback/cdmhost/appcontainer_windows.go` names the folders the host reads; `sandbox_windows.go` holds the decision and the child's self-checks.
- The child is the same `sona.exe`, started with `CreateProcess` and `PROC_THREAD_ATTRIBUTE_SECURITY_CAPABILITIES` (Go's `os/exec` cannot pass it, so the parent creates the process itself and keeps its own handle for the kill).

**Controls.**

| Area | Rule |
| --- | --- |
| Identity and network | Profile `sona.cdmhost` (created on first spawn, kept in the user's registry) holds no capabilities, not `internetClient`, not `privateNetworkClientServer`. Windows checks each access against the user and the profile's SID (and ALL APPLICATION PACKAGES), and the network stack refuses all the child's traffic: a TCP `connect()` off the machine fails with `WSAEACCES`. It does **not** stop a connection to a socket of its own on the loopback or a UDP `connect()` (which only sets the peer), so the self-check uses neither |
| Reads | What ALL APPLICATION PACKAGES can read (the Windows folder, Program Files) plus what Sona grants the SID: read and execute on the program's folder (executable, shim DLL, bundled GStreamer), GStreamer's `bin`, `lib`, `libexec` (and `GST_PLUGIN_*` folders), the CDM folder (`SONA_CDMHOST_CDM_DIR`) and the shim DLL's folder (`SONA_CDM_SHIM`, development builds). Sona's config, data and state, the user's profile and other users' are out of reach |
| Writes | Only the package folder `%LOCALAPPDATA%\Packages\sona.cdmhost\AC\sona-host` (temporary files, GStreamer's plugin registry) |
| Grants | The parent adds one access-control entry naming only the profile's SID (read and execute, inherited) to each folder the SID cannot read yet, at run time, before every child starts. It never removes an entry, replaces a list or grants a drive root (`grantAccess` refuses one). The installer grants nothing; the uninstaller only removes entries |
| After an update | MyGo's `swapFiles` renames new files in; a same-volume rename keeps the access list a file was made with, so the new files lack the folder's entry. `grantNeeded` checks the program too; when it lacks the entry the tree inherits the folder's list again (`TreeSetNamedSecurityInfo`, `TREE_SEC_INFO_RESET_KEEP_EXPLICIT`) and the log says `cdmhost: granted the sandbox read access to a folder` |
| Job object | Killed when the parent's last handle closes (the child cannot outlive a crashed parent); one active process; no desktop, clipboard, global atom, display-setting or system-parameter access; no breakaway |
| Process | No child processes (`PROCESS_CREATION_CHILD_PROCESS_RESTRICTED`; GStreamer scans plugins in the process, `GST_REGISTRY_FORK=no`, and `DETACHED_PROCESS` is set, because a console process would start `conhost.exe`, which the restriction refuses; the child has no console). Heap corruption ends the process; bottom-up ASLR; no legacy extension points or fonts from outside; no images from remote shares or files with a low integrity label (a file the child wrote cannot be loaded, plugin registry entries included). Only its three pipes are inherited (explicit handle list); it is suspended until it is in the job |
| Environment | `childEnv` drops credential-like names. `TEMP` and `TMP` point to the package folder; `GST_REGISTRY_1_0` names a registry file there, never the parent's own (the UI process loads GStreamer plugins from its registry, so a child that could write it could name a plugin for the parent). Windows points `%LOCALAPPDATA%` and `%APPDATA%` of an AppContainer process into its package folder, so the parent names the folders to hide (`SONA_CDMHOST_HIDDEN_DIRS`) |
| Self-check | The child checks its token (`TokenIsAppContainer`, low integrity), that `connect()` to 192.0.2.1:9 fails with `WSAEACCES`, and that it cannot list Sona's folders or the user's `AppData\Local` and `AppData\Roaming` (`Sandbox.AppContainer`, `NetworkDenied`, `FilesHidden`). Diagnostics says "Sandboxed by Windows" only when all three hold |
| No sandbox, no CDM | Where the profile, the grants or the process creation fail (an old Windows, a policy that refuses AppContainers, a program folder the account cannot change and ALL APPLICATION PACKAGES cannot read) the parent starts the child unconfined and says why (gap `no_appcontainer`). The child **does not load the CDM** without the AppContainer and the network refusal (`Sandbox.loadsCDM`, `ErrSandbox`, as on Linux): Diagnostics reads "Blocked" and "Not sandboxed", and only previews and library uploads play. A test binary alone honours `SONA_CDMHOST_ALLOW_UNSANDBOXED=1`; no release does |
| Removal (`cdmhost.RemoveSandbox`, `sona --remove-sandbox`) | The uninstaller runs it before deleting files; the portable `.zip` user runs it before deleting the folder. It removes the SID's explicit entries from the folders the parent grants and from every folder under `<data>\widevine` (the CDM itself, the user's data, stays), then `DeleteAppContainerProfile` and the package folder. It does the same for every add-on profile (`sandbox.RemoveProfiles`, `sona.addon.<id>`): the entries on the add-on's folder, its data folder (which stays) and, for Sona's own add-ons, the program's folders. IDs come from disk (`ProfileIDs` accepts only add-on-shaped names; only names are listed, data is never read). A failing step does not stop the others (non-zero exit naming each failure); it can run again |

**Tests** (`sandbox_windows_test.go`, on windows-2025 in `ci.yml`'s "Windows build", step "Sandbox tests", with `SONA_CDMHOST_REQUIRE_SANDBOX=1` so a refusal or skip fails; the whole host and native suites then run through the sandbox).

- `TestAppContainerConfinesChild`: outbound `connect()` and a connection to a loopback listener of the test fail; no read in an ungranted folder, no write under the profile, no app data listing, no process; it reads and loads the real CDM, writes its temp and registry folders, and registers an MMCSS "Pro Audio" thread.
- `TestAppContainerKill`, `TestSandboxedHostReports`, `TestSandboxedHostReportsMMCSS` (skipped without an audio endpoint), `TestGrantAccess`, `TestReadFolders`, `TestSandboxLoadsCDM`, `TestSandboxGaps`, `TestEnvHelpers`.
- `TestRemoveSandbox` (its own profile, never `sona.cdmhost`): registry mapping, package folder and every entry of its SID are gone, the CDM file stays, a second run succeeds. `TestRemoveProfiles` does the same for add-on profiles. `build/windows/smoke.sh` (in `release.yml`) installs and silently uninstalls and checks the profile is gone.

**Residual risks.**

- **Audio from the AppContainer is not verified on hardware** (the runners have no audio endpoint; CI plays to `fakesink`). WASAPI should work through the audio service without a capability. If a Windows build refuses it the symptom is no sound with a working CDM, and the fix is a capability in the profile, which this section would then list.
- **Entries stay while Sona is installed.** They are not removed when the child exits (that would rewrite thousands of entries per start). They go with the folders or `sona --remove-sandbox`. A portable `.zip` deleted without it leaves the profiles, package folders and the entries on the Widevine folder, which grant read and execute to an identity only Sona's child holds.
- **Same-user processes.** An AppContainer protects the user from the child, not the child from the user's other processes: a medium-integrity process can read the decrypted audio from the child's memory, as with any player.
- **Kernel and win32k** are shared and reachable; the mitigations stop short of arbitrary-code guard and code-integrity guard, which the CDM and GStreamer plugins would not survive. A kernel or `win32k` exploit in the CDM or a plugin is not contained.
- **Read access** to the Windows folder, Program Files and the program's, GStreamer's and the CDM's folders; the folders the child can write hold nothing it can load.
- **In-process plugin scan.** A plugin that crashes during the scan takes the child down the first time; the scan is slower than the forking scanner's first run.
- **Motion artwork decodes in the UI process** on all three platforms (Media Foundation on Windows, AVFoundation on macOS, libav through GStreamer on Linux) with the user's rights and no sandbox. The files come from the motion cache, fetched from Apple's CDNs only; on Windows and macOS the decoders are the system's own, and Sona packages no video codec there.
- **Self-check limits.** `NetworkDenied` is one refused connect and `FilesHidden` four listings: they catch a child that is not in the AppContainer, not every hole. Offline with no route, the refused `connect()` may fail with another error than `WSAEACCES`; the CDM is then not loaded until the next start online.
- Windows 10 and later only; `windows-2025` is the only version tested.

### CDM host pipe limits

**What it does.** The parent reads frames and events from the child (`internal/playback/cdmhost/host.go`, `gobFrames`, `checkEvent`) and treats the child as hostile.

**Threats.** A compromised child exhausts the parent's memory, floods Apple's licence server with the account's token, or sends oversized values.

| Limit | Value | Notes |
| --- | --- | --- |
| Frame size | 16 MiB (`maxChildFrame`) | Checked on gob's length prefix before gob allocates. The largest legitimate frame is a music video picture (about 630 KB at SD, at most about 5.5 MB at the 1920×1920 limit) |
| Queued events | 1024 (`maxQueuedEvents`) | Beyond it position samples are dropped and any other event ends the child |
| `EventMessage` data | 64 KiB (`maxMessageData`) | Licence requests and renewals are a few KiB |
| Event `Session` | 256 bytes (`maxEventSession`) | |
| Event `Err` | 16 KiB (`maxEventErr`) | |
| Renewals | One goroutine per host (`native/renewals.go`) | A message for a session the engine does not own is dropped; a newer message for a session replaces its waiting one, so memory is bounded by sessions × 64 KiB and Apple sees one renewal request at a time. Pending messages are dropped when the host exits |

A violation kills the child; `Err` wraps `errMisbehaved`. The child stays free of network access: it only sends the messages.

**Tests.** `TestOversizedFrameKillsChild`, `TestEventFloodIsBounded`, `TestGobFramesPassThrough`, `TestOversizedEventPayloadKillsChild` (`cdmhost/frames_test.go`); `TestRenewalFloodIsBounded` (`native/renewal_test.go`: 5,000 maximum-size messages for a live and for unknown sessions with Apple's endpoint held; the goroutine count stays flat).

### Native add-ons

A native add-on (`site/src/content/docs/reference/addons.md`) is a program somebody else wrote that Sona runs beside itself: the one component that runs code the user chose rather than code Sona shipped. It speaks protocol v2 over its standard input and output.

**What it does.** It hears Sona's events and sends calls, each behind a permission the user approved; it contributes menu entries, palette commands and settings rows; it may keep files in a data folder of its own. Bundled add-ons are Sona's own executable started with `--addon <id>` and run under the same sandbox.

**Threats.** An add-on that is malicious, or turned so by an update or dependency, wants to:

- read what the user's account can read (documents, `~/.ssh`, browser profiles, the keyring, Sona's settings and tokens);
- reach local services of the session (D-Bus and through it the Secret Service, agent sockets, X11/Wayland, the audio server);
- send what it reads to a server, or scan the user's network;
- push keystrokes into the user's terminal (`TIOCSTI`) or read it;
- signal, trace or read the memory of the user's other processes, Sona's among them;
- outlive Sona;
- use kernel attack surface no add-on needs (namespaces, `io_uring`, `bpf`, `ptrace`);
- read or write another add-on's data.

**What the sandbox gives an add-on.**

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Its own folder | Read-only and runnable, a bind mount in its own root | Read | Read and execute (an entry for its AppContainer) |
| Its data folder (`<state>/addons/<id>/data`, `SONA_ADDON_DATA`) | Read and write, never run (`noexec`, no Landlock execute) | Read and write | Read and write (an entry for its AppContainer) |
| The rest of the user's files | Not there: the root is a new tmpfs that holds only what is listed here | Home, `/Users`, `/Volumes`, temporary folders and the keychain folder are denied to read and write | Not granted: an AppContainer reaches only what its SID was granted, plus the system folders ALL APPLICATION PACKAGES may read |
| System programs and libraries | `/usr`, `/bin`, `/sbin`, `/lib*`, Nix and Guix stores read-only; a short list of `/etc` files (certificates, resolver, `passwd`, `nsswitch.conf`, loader cache, time zone) | Everything not denied above stays readable | The Windows folder and Program Files |
| Without `network` | A network namespace with no interface; `socket()` refused for every family but an anonymous `AF_UNIX` pair; Landlock denies TCP (and UDP where the ABI has it) | `(deny network*)` | No capability: every connection refused |
| With `network` | The host's network namespace; `socket()` for `AF_INET` and `AF_INET6` only | Network not denied | The `internetClient` capability: the internet only, not the loopback or private network |
| Unix sockets | None exist in its root; `socket(AF_UNIX)` is refused unless code names a socket (only the Discord add-on) | Denied with the network (a named socket is allowed back) | None reachable |
| Other processes | Its own PID namespace: it sees only itself and its children | Not hidden; same-user signals are possible | Not reachable from an AppContainer; the job limits it to 64 processes |
| The terminal | New session, no controlling terminal; standard descriptors are pipes (checked by the init); no `/dev/tty`, `/dev/pts` | New session; terminal devices denied to read, write, `ioctl` | Created detached, no console |
| Ends with Sona | `Pdeathsig` on the init, which is PID 1: when it dies the kernel kills everything in the namespace | Process group; an add-on must exit when its input ends | Job object with kill-on-close |

**Linux start.** Sona starts a copy of its own executable (`/proc/self/exe`, with a request in the environment) in new user, mount, PID, IPC and UTS namespaces, plus a network namespace unless the add-on has `network`; the user namespace maps the user's uid onto itself and gives the copy `CAP_SYS_ADMIN` in it alone. That copy is the add-on's init (`internal/addons/sandbox`: `linux_helper.go`, `linux_view.go`, `linux_confine.go`):

1. Closes every descriptor it doesn't need; refuses to go on if one of the standard three is a terminal.
2. Builds the new root: a tmpfs with read-only bind mounts of the system's files, the add-on's folder and the extra read folders, a `noexec` bind of the data folder, a minimal `/dev` (`null`, `zero`, `full`, `random`, `urandom`) and its own `/proc`; `pivot_root`s into it, drops the old root, remounts it read-only. Every source is opened before the first mount, so one under `/tmp` (an AppImage) still binds.
3. Sets `no_new_privs` and applies Landlock (the same places, plus the abstract-socket and signal scopes where the ABI has them).
4. Clears ambient capabilities and installs the seccomp filter (the CDM host's list; `socket` only for the families above; `clone3` and foreign ABIs ENOSYS).
5. Starts the add-on from that thread (so it inherits Landlock and the filter), reports on a pipe the add-on's descriptors don't include, and stays as init: it forwards termination signals, reaps orphans and exits with the add-on's status.

Sona never opens, lists or follows anything inside the data folder (it makes the folder and a `tmp` folder; a link in `tmp`'s place is removed, never followed), so a hostile add-on cannot point Sona at a file.

**When the sandbox can't be set up, third-party add-ons fail closed.** `addons.Start` returns a `*sandbox.Error`; the supervisor does not start or restart the add-on (not a crash), logs the reason and Settings → Add-ons says it (`AddonNoSandbox`). No setting, environment variable or flag runs such an add-on unsandboxed: only a Go test binary can (`testing.Testing()` and `SONA_ADDON_UNSANDBOXED=1`). There is deliberately no user-visible "run without the sandbox" switch, and Sona ships no privileged helper to get around a restricted user namespace.

| Reason | Cause | Way out |
| --- | --- | --- |
| `userns_restricted` | Ubuntu 23.10+: `kernel.apparmor_restrict_unprivileged_userns=1` creates the namespace without capabilities unless a profile allows the program | An AppArmor profile for Sona's program that allows `userns`, or `sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0` |
| `no_userns` | The kernel (`user.max_user_namespaces=0`, `kernel.unprivileged_userns_clone=0`), a container or Flatpak refuses user namespaces | Allow them, or run the `.deb`, RPM or AppImage |
| `no_seccomp` | The syscall filter can't be built (not amd64 or arm64) or installed | None |
| `no_seatbelt` | `/usr/bin/sandbox-exec` is missing, refused the profile, or the profile did not hide the home when probed | None |
| `no_appcontainer` | Windows could not create the profile, grant the folders or start the process | Run the add-on from a folder the account owns |
| `unsupported` | An operating system with no add-on sandbox | None |
| `setup_failed` | Anything else (a refused mount, `pivot_root` in a container whose root is not a mount, an init that ends before it reports and says its exit status; 127 is the dynamic loader failing); the add-on's log has the detail | |

**Rule: Sona's own add-ons (`lastfm`, `listenbrainz`, `discord`) run unsandboxed where the sandbox can't be set up.** When `addons.Start` fails with a `*sandbox.Error`, the supervisor starts a code-registered bundled add-on again with `Spec.Unsandboxed`: a plain child process with Sona's rights (still in its own process group or job object, with the environment allowlist, its data folder, credentials only in `hello`, and the protocol and permission checks).

- The decision is made on the registry (`Entry.Bundled`, from `BundledEntries`), never on the ID string; a user folder claiming a reserved ID is refused by the scanner; `Spec.Unsandboxed` is set only there. The log gets a `sona:` note with the reason and `AddonInfo.Unsandboxed` carries it to Settings → Add-ons ("Running without isolation: …").
- Rationale: this is no wider than Sona's own code in Sona's process. Without it Last.fm and Discord would stop working in the Flatpak and on stock Ubuntu 23.10+.
- Cost: on those hosts the three add-ons have no isolation: a flaw in their code (parsing a Last.fm or ListenBrainz reply, Discord's IPC) is a flaw in a process with the user's rights, the network and the keyring item `addon.<id>`.
- Third-party native add-ons and `addons dev` runs are not affected; WebAssembly add-ons have no sandbox to lose.

**Rule: what Sona's own add-ons need to start.** A bundled add-on is Sona's own executable, so the dynamic loader must find the libraries it links. The published Nix package's binary has no rpath (its wrapper sets `LD_LIBRARY_PATH`).

- `LD_LIBRARY_PATH` is inherited by Sona's own add-ons only (`bundledEnv`). `LD_PRELOAD`, `LD_AUDIT`, `GST_*` and every other variable stay out; a user's add-on never has `LD_LIBRARY_PATH`. The folders it names are the install's own, already bound read-only (`sandbox.ProgramReads`), so no new place to read and none to write.
- No new bind: on NixOS the executable, its loader and libraries are in `/nix/store`, which every add-on's root already binds read-only.
- A bundled add-on is never switched off by the crash rule (which exists so a third-party add-on that keeps crashing stops costing CPU). The supervisor restarts them every 30 s while Sona runs, saves nothing and ignores any saved `enabled` of theirs; their on/off is Settings → Connections' alone. `AddonInfo.Reason` (`ended_at_start`, `no_hello`, `stopped`, `start_failed`) says why one isn't up.

**Residual risks.**

- **`network` is any address.** On Linux and macOS the add-on can reach every host and port the computer can, the LAN and loopback services included. Sona does not broker the traffic (enforceable only under the WebAssembly host). On Windows `internetClient` is narrower: no private network or loopback, so an add-on that talks to a home device needs another platform for now.
- **No resource limits** on Linux and macOS (Windows' job limits the process count): an add-on can fill its data folder or memory. A cgroup is not available to an unprivileged process.
- **Kernel attack surface.** The seccomp filter denies a list, not everything but a list; Landlock, the namespaces and `no_new_privs` are further layers.
- **Linux without Landlock** (kernel before 5.13): the root, namespaces and filter confine the add-on and the second check of files is missing. The add-on's log says so on each start.
- **macOS is a deny-list.** `(allow default)` with the user's data denied: the rest of the system's files (`/etc`, `/Library`, `/Applications`), Mach services other than the keychain's (clipboard, distributed notifications, Apple Events) and other processes of the user stay reachable, and an add-on with `network` can connect to Unix sockets. `sandbox-exec` is deprecated; its absence fails closed. The profile is probed on each start (it must accept a program and hide the home directory, or the add-on does not run).
- **Windows.** An AppContainer reaches only what ALL APPLICATION PACKAGES may read, so the runtime must be in the Windows folder, Program Files or the add-on's folder. The SID's entries and profile stay until `sona --remove-sandbox` (see "Windows sandbox"). An add-on `sona addons dev` ran from outside the add-ons folder leaves its entry on that folder; the profile goes.
- **Bundled add-ons** are confined as any other; they read Sona's install folder and not the user's config, state or keyring. Discord's add-on alone is given Unix sockets ("Discord IPC sockets").
- **The protocol is the channel.** Everything an add-on may do to the rest of Sona goes through protocol v2's permissions, checked on every call; the sandbox does not widen them and they do not widen the sandbox, except `network`, which has no call.

**Tests.**

- `internal/addons/sandbox` (Linux; CI's playback job lifts the AppArmor restriction and sets `SONA_ADDON_REQUIRE_SANDBOX=1`, which turns a skip into a failure): without `network` no TCP, netlink or Unix socket, with it TCP but still no Unix or netlink; no read in the home outside its folders, no listing of `/home`, `/root`, `/run`, `/sys`, `/mnt`, `/var`, no write to its own folder, `/` or `/tmp`, no run from the data folder; no controlling terminal or terminal descriptor; sees at most itself in `/proc` and cannot signal Sona; a Unix socket is reachable only when the policy names it; `Kill` ends a process that left the session; the loader's `LD_LIBRARY_PATH` reaches the add-on (`TestLoaderPathAndItsFolderReachTheAddon`); an init that dies before it reports says how (`TestAnInitThatEndsWithoutAReportSaysHowItEnded`).
- `internal/addons`, `internal/services`: the environment allowlist and data folder, a data folder never removed, a sandbox that can't start leaves the add-on refused with the reason and not restarted, revoking `network` stops it; for Sona's own add-ons `TestBundledAddonsGetTheLoaderPathInBothStarts`, `TestAddonsBundledAreNeverSwitchedOffByTheCrashRule`, `TestAddonsBundledStuckSwitchesHealAtStart`.
- `internal/addons/sandbox/seatbelt_test.go` (the profile's rules and order), `profiles_test.go` (which add-on IDs have a profile to remove), `internal/ui/features/settings` (every reason has words). `TestRemoveProfiles` runs in the Windows job.
- Not run on those systems: the macOS add-on sandbox and the Windows AppContainer path for add-ons are type-checked (and for macOS the profile text tested) but only the Windows removal is run in CI.

### Discord IPC sockets

**What it does.** Discord presence needs Discord's IPC socket (Unix) or named pipe (Windows).

**Threats.** Another local user creates `/tmp/discord-ipc-0` (or a pipe of that name first) and receives the now-playing track.

**Controls: Sona's own client** (`internal/discord/ipc_unix.go`, `ipc_windows.go`).

- **Unix.** Candidates are `Lstat`ed and must be sockets (not symlinks) owned by `getuid()`. The parent directory must be owned by the user, or be a root-owned directory that is not group/world-writable or is sticky (`/tmp`). Temp directories are probed only when `XDG_RUNTIME_DIR` is unset.
- **Windows.** Discord listens on `\\.\pipe\discord-ipc-0` to `-9`, and pipe names are global. Each pipe is opened with `SECURITY_SQOS_PRESENT | SECURITY_IDENTIFICATION` (the server can identify Sona, never impersonate it); before anything is written `GetNamedPipeServerProcessId` gives the server process, whose token's user SID must equal Sona's (a process Sona may not query counts as another user's). A failing pipe is closed and the next tried.

**The add-on's socket exception.** On Linux and macOS Discord presence is the bundled `discord` add-on (`internal/addons/own/discord.go`), the one add-on given a socket; the same ownership checks apply at both ends.

- **What is named.** Sona (`discord.Sockets`, with the Unix checks above) lists the sockets present when it starts the add-on: `discord-ipc-0` to `-9` in `$XDG_RUNTIME_DIR` (in `$TMPDIR`, `$TMP`, `$TEMP` or `/tmp` only when it is unset, which is macOS' case) and in the Flatpak and Snap folders Discord uses under it. Each must be a socket (not a link) of the user's, in a folder only the user can replace it in. These, and no other path, are `Spec.Sockets` (`internal/addons/sandbox`), which only code sets: a manifest has no field for it and only `discord` gets any (`addonRunner.shareDiscord`). The add-on is told the list in `SONA_DISCORD_IPC` and dials only those (`discord.NewAt`), after the same checks.
- **What that allows.** Linux binds each named socket into the add-on's new root at its own path (the session bus, audio server, Wayland and every other socket in the folder are not there) and lets `socket(AF_UNIX)` through seccomp, which it refuses otherwise; with no Discord running none is named and the add-on has no Unix socket. macOS adds `(allow network-outbound (literal "<socket>"))` per socket over `(deny network*)`. The add-on has no `network`: no TCP, UDP, netlink or loopback.
- **What the add-on could do with it.** Talk to the user's Discord over its IPC with the application ID it was given: set or clear an activity and read Discord's answers. It holds no Discord token or other secret, and knows of the music only what any add-on is told: nothing of a private listen or preview.
- **A socket Discord makes later** is not reachable (a bind mount shows the sockets that existed at start). The add-on reports each failed attempt (`connection`); Sona restarts it only when the sockets it now finds differ from those it named. It never widens the list to a folder.
- **Windows keeps it in Sona.** An AppContainer reaches a named pipe only where the pipe's own access list names the container, which is Discord's to set; widening the container or changing another program's pipe list is not narrow or Sona's to do. So `services.Platform.DiscordInProcess` is set by `cmd/sona/integrations_windows.go`, the add-on is not listed or started there, and the pipe checks above protect it.

**Tests.**

- Unix: `TestIgnoresUntrustedSockets` (a regular file, a symlink, another uid's socket, temp sockets while a runtime directory exists, the fallback when it does not). Windows ("Discord pipe tests" in the Windows job): `TestRefusesAnotherUsersPipe` (LocalSystem's pipe is refused before a byte reaches it), `TestSetActivityOverOwnPipe`, `TestProcessUserIsTheCurrentUser`.
- `TestOnlyTheNamedSocketNotItsNeighbours` (`internal/addons/sandbox`, real sandbox: the add-on reaches the one socket and none beside or under it, and still has no TCP or netlink socket), `TestUnixSocketOnlyWhenNamed`, `TestNoNetworkWithoutThePermission`.
- `internal/services`: `TestDiscordAddonIsGivenDiscordsSocketsOnly` (exactly Discord's sockets, not `discord-ipc-10`, a `.lock`, another application's folder, a file or link named like one, nor the bus, Wayland or PipeWire; no other bundled add-on has a socket), `TestDiscordAddonRestartsWhenDiscordsSocketsChange`, `TestDiscordAddonIsAbsentWhereItsPresenceStaysInSona`, `TestOnlyTheDiscordAddonReportsAConnection`. `internal/addons/own`: `TestDiscordAddon…` over the real protocol and a fake socket.

### Music videos

**What it does.** Music videos play through the same CDM host child as songs: the CDM decrypts and decodes the video rendition with its own decoder (`internal/playback/widevine`, `cdmhost`) and the child paces the pictures against the audio clock (`docs/architecture.md`, "Parent and child").

**Threats.** Protected content leaving the child in a savable form; a compromised child abusing the picture path.

**Controls.**

- **What leaves the child:** decoded pictures only, as I420 planes, one at a time when due. The clear bitstream and keys never go to the parent; the parent only sends the child the encrypted segments it fetched.
- **Checks in the parent** (`cdmhost/video.go`, `host.go`): a picture is dropped before `OnVideoFrame` unless both sides are positive and at most 1920 (`MaxVideoSize`) and its data is exactly the I420 size (`I420Size`). The general frame limit (16 MiB, "CDM host pipe limits") still bounds the message.
- **Memory only** (`internal/playback/video`): the surface keeps only the latest picture, never a backlog, never on disk, in a cache or a log; the engine clears it when the item stops being a video.
- **No serving:** the UI draws in the same process (`internal/ui/media`, `kit.VideoFeed`); no HTTP handler, loopback or network listener serves pictures.
- **Quality:** SD only. Apple licenses HD and 4K only to hardware-backed CDMs (HDCP) and Sona never works around that (`docs/apple-music-reference.md`, "Music video").

**Tests.** `TestVideoFrameValid`, `TestI420Size` (`cdmhost/videotime_test.go`); the surface tests (`internal/playback/video/surface_test.go`); the engine test that only the loaded video's pictures reach the surface (`internal/playback/native/video_test.go`).

### Dolby Atmos through the system renderer (macOS)

**What it does.** With Spatial Audio set to Dolby Atmos on macOS, the CDM host child decrypts the Atmos (E-AC-3) rendition as it does AAC and hands the still-compressed access units to an `AVSampleBufferAudioRenderer` in the same process (`gst/surround_darwin.m`), which decodes and spatialises them (`docs/architecture.md`, "Spatial Audio"; an approved decision).

**Threats.** Decrypted audio reaching somewhere other than the system's audio output: disk, the pipe, another process.

**Controls.**

- The renderer runs in the child under the same Seatbelt profile (no network, no file writes, no keychain); no new process, helper or XPC service.
- Access units go from the child's decrypt straight to the renderer in memory; none is written anywhere or sent over the pipe (the parent gets position, state and, from a second silent decode in the child, the three band levels below).
- The path refuses to load under a non-system sink (`fakesink`, a test or probe sink).
- Other platforms report it unsupported (`Capabilities.SpatialAtmos` false) and play the stereo renditions.

**Residual risk.** As with any player, a same-user process can read decrypted media from the child's memory, and macOS's audio stack handles the stream once it is handed to the renderer.

### Band levels of what plays

**What it does.** The now-playing mark in a row (`kit.EqualiserBars`) is a three-bar level meter (bass, mids, highs of what is heard). The audio exists only in the CDM host child, so the child measures it and sends the parent the result (`docs/architecture.md`, "Band levels").

**Threats.** Decrypted audio leaving the child in a recoverable form; a compromised child abusing the levels path; levels of another item or moment.

**Decision (maintainer-approved).** The child may send derived band loudness to the parent: per 20 ms window, three band levels only, never samples and never a waveform or envelope fine enough to reconstruct audio. This, a clear host's preview contour ("Preview contours") and decoded music video pictures are the only things that leave the child about what it plays. Decrypted audio never leaves the child otherwise.

**Why it is not audio.**

- **What leaves** (`levels.Batch`, `internal/playback/levels`): a track generation, a track position and per window three bytes: the RMS of the mono mix below 250 Hz, 250 Hz to 4 kHz and above 4 kHz, each read against its own recent range and the loudest band's, mapped to 0..255 and smoothed (10 ms attack, 90 ms release). 150 bytes a second.
- **What it cannot carry:** no samples, no phase, no spectrum finer than three bands, nothing finer than 20 ms. Three smoothed numbers 50 times a second are a loudness contour, what an on-screen visualiser shows; no sound, speech or tune can be made from them. A compromised child could encode data in them, at 150 bytes a second of values the parent reads only as bar heights, and it already holds the child's pipe.
- **Only when the parent asks** (`cdmhost.Options.OnLevels`): the Replay reel's host and every test host do not, and the child then measures nothing. The measurement is of what the child is about to play anyway (the mixer's output, or the file lane's decoded buffers after its first `audioconvert`); the audio is copied nowhere and nothing is written to disk or a log.

**Controls.**

| Control | Rule |
| --- | --- |
| Checks in the parent (`levels.Batch.Valid`, `cdmhost/host.go`) | A batch is dropped unless it holds whole windows, 1 to 64 of them, at a step of 5 to 250 ms from a non-negative position. The general frame limit still bounds the message |
| Memory only (`levels.Holder`) | At most 3 s of at most 3 items; a batch for a track the engine did not hand the host is dropped; cleared when playback stops or the engine closes. Nothing goes to disk, a cache, a log or the diagnostics bundle |
| No other channel | The levels cross the same pipe as every child frame under the same sandbox. The child makes no request; the parent sends nothing about them to anyone; the UI reads them in process; no HTTP handler, loopback or network listener serves them; they never go through the event bus |
| Backpressure | The child never waits for the parent for them (a batch is dropped when its channel is full) |
| Right item and moment | Levels carry the track position and the engine names each generation's item, so another item's levels are never found; the bars fall back to their own motion |

**Tests.** `TestLevelsFrameRoundTrip`, `TestHostDeliversLevels`, `TestUploadLevelsAreSentForTheTrack`, `TestPipelineLevelsAreSentForTheTrack`, `TestNoLevelsUnlessAskedFor` (`cdmhost/levels_test.go`); `TestBatchValid` and the holder tests (`levels`); `TestLevelsBelongToTheItemOfTheirTrack` (`native/levels_test.go`).

### Preview contours

**What it does.** The Replay reel starts each song's 30-second preview where the music lifts (`docs/architecture.md`, "The Replay reel's sound"). The UI process loads no GStreamer plugins, so the reel's own host decodes the clip and answers with its loudness: the mean power of the mono mix per 100 ms (`gst.Contour`, `opContour`, `Host.Contour`).

**Threats.** Protected audio measured and sent out; a compromised child abusing the reply; the parent holding more than it asked for.

**Decision (maintainer-approved).** Only a clear host (`cdmhost.Options.Clear`: no CDM loaded, `server.clear`) measures; any other host refuses the request. The file is one the parent downloaded itself, unencrypted from Apple's CDN, and sent whole with the request.

| Control | Rule |
| --- | --- |
| Clear hosts only | `server.contour` fails unless `opInit` made the host clear and no CDM is loaded; the CDM pipeline's audio is never measured this way |
| Not audio | One float per 100 ms, no phase or spectrum: about 300 numbers for a clip, nothing a sound can be made from |
| Bounded | The parent asks for at most a minute (`previewContourSpan`) and rejects a reply longer than that span; decoding stops at 10 s (`contourTimeout`) |
| Memory only | Decoded in the child's memory, never played, written or logged; the parent keeps only the start it picks |

**Tests.** `TestContour` (`gst`), `TestClearHostMeasuresAFile` (`cdmhost`), `TestPreviewContourMeasuresTheWholeClip` (`native`), `TestReelLift` and `TestReelSoundStartsWhereThePreviewLifts` (`services`).

### Apple's translations

**What it does.** Sona's UI text in other languages comes first from Apple Music's own web strings, fetched from music.apple.com at run time and cached (`internal/i18n/applestrings`; `docs/ui-architecture.md`, "Strings and locales").

**Threats.** A network attacker (or Apple serving something unexpected) gets text into the UI that misleads, breaks rendering or runs as code.

**Controls.**

| Stage | Rule |
| --- | --- |
| Requests (`bundle.go`, `store.go`) | Plain `GET`s of `/us/home`, the index script it names and one locale's bundle; browser User-Agent, no credentials or cookies; through the start-up gate (after first paint). Redirects stay on `https://music.apple.com` (at most 5). Caps: page 4 MiB, index script 16 MiB, bundle 4 MiB (read to the cap plus one byte). Cached URLs are trusted only under `https://music.apple.com/assets/`; cache file names come only from locale tags matching `^[a-z0-9]+(-[a-z0-9]+){0,3}$` |
| Parsing (`bundle.go`) | The bundle is a JS module read as data, never run: string constants and one object literal of string keys and values, JS escapes decoded. Calls, template substitutions, numbers, arrays or anything else fail the whole bundle |
| Conversion (`mapping.go`, `icu.go`) | Only the keys `apple-keys.json` maps are read. Each becomes an ICU message for its Sona message: Apple's `@@name@@` placeholders are renamed through the reviewed mapping and ICU syntax characters in Apple's text are quoted, so Apple's text cannot add arguments, selects or plurals. Dropped when an Apple placeholder has no Sona argument, a Sona argument is missing, the plural shape differs, or it is over 4 KiB |
| Cache (`store.go`) | `<cache>/strings/index.json` and `<apple-tag>.json`, written atomically. A file over 1 MiB, with unknown fields, another format version or an untrusted URL is ignored and fetched again. Messages are kept only for IDs the current mapping has |
| Rendering | `internal/ui/i18n` parses with MyGo's `i18n.ParseMessage`; one that fails is left out (logged once) and English shows. The result is drawn as text, never as markup or code. A locale is shown only when its layers translate 90% of Sona's messages |

**Tests.** `internal/i18n/applestrings`: `TestParseBundleModuleRejectsCode`, `TestToICURefuses*`, `TestConvertKeepsOnlyMappedCheckedMessages`, `TestStoreRefusesOversizedBundle`, `TestStoreStaysOnApplesOrigin`, `TestStoreIgnoresEnglishAndDamagedCache`; `internal/ui/i18n` `TestLayersAppleThenCommunityThenEnglish`.

**Residual risk.** Sona trusts music.apple.com over TLS for what the strings say: Apple (or anyone who can serve that origin) can put misleading wording in place of a mapped message, within its placeholders and the size cap.

### Lyrics from other services

**What it does.** Besides Apple's, Sona shows lyrics from Musixmatch, LRCLIB and NetEase Cloud Music (`internal/lyrics`; `docs/architecture.md`, "Lyrics").

**Threats.** A service (or network attacker) sends text that misleads, breaks rendering or runs as code; a service learns more about the user than the song; Musixmatch's user token leaks.

**Controls.**

- **Requests** (`provider.go`, `services/lyrics.go`): only from Go, after first paint, through the start-up gate, to fixed `https` hosts (`apic-appmobile.musixmatch.com`, `lrclib.net`, `music.163.com`); redirects stay on `https` (at most 5). The UI never talks to them. Each request carries the song's title, artist, album, length and ISRC, a `Sona/<version>` User-Agent, no cookies or Apple credentials. Bodies are read to 8 MiB. Each provider has a 10 s timeout, its own pace and backoff.
- **Musixmatch's token** (`musixmatch.go`): anonymous (`token.get`, no account), in the keyring with the 0600 file fallback (`store.OpenSecretWith`, key `musixmatch`), never in SQLite or settings. Added to the query only when sending; a transport error is rewrapped without its URL, so it never reaches an error or log. A token Musixmatch rejects is replaced once; a captcha answer is a rate limit (15 minutes' rest).
- **Parsing** (`lrc.go`, `musixmatch.go`, `netease.go`): JSON into fixed structs; LRC, richsync and subtitle bodies are data (timestamps and text), never markup. A result whose song does not match (title, artist, length within 3 s, or the ISRC) is dropped.
- **Cache** (`cache.go`): the parsed `lyrics.Lyrics` JSON per provider, song and translation language in `lyrics_cache`; an entry that doesn't decode is ignored and refetched.
- **Rendering:** plain strings in the lyrics DTO, drawn as text.

**Tests.** `internal/lyrics`: `TestMusixmatchKeepsTokenOutOfErrors`, `TestMusixmatchCaptchaAndTokenRenewal`, `TestMusixmatchMatchesByISRC`, `TestLRCLIB`, `TestNetEase`, `TestRateLimitBacksOff`, `TestLimiter`, `TestCachePositiveAndNegative`.

**Residual risks.**

- Each service sees which songs the user looks up lyrics for and the user's IP address. Sources can be switched off in Settings → Playback → Lyrics; NetEase is off by default.
- The services decide what the lyrics say; a wrong match is limited by the title, artist and length checks.
- Musixmatch's endpoint and token flow are the ones its own apps use, not a documented API; if it changes or refuses, other sources' lyrics show.

### TuneIn metadata

**What it does.** While a local broadcaster plays, Sona shows the song its stream names; for stations Apple serves through TuneIn it also shows TuneIn's profile (`internal/tunein`, `internal/playback/native/broadcast.go`, `onair.go`; `docs/architecture.md`, "Parent and child").

**Threats.** A service (or network attacker) sends text that misleads or breaks rendering; a request is steered to another host; listening data leaves Sona.

**Controls.**

- **Requests:** from the parent only (the child has no network; the UI never contacts these hosts), to one fixed `https` host, `opml.radiotime.com` (`Describe.ashx?id=s…&render=json`). The station ID is not free text: `tunein.StationID` takes it from the `ti_ad_params` of Apple's own play URL, only when that URL is on `tunein.com` and the value matches `^s[0-9]{1,12}$`; `Describe` refuses anything else before building a request. No search by name. Responses are read to 256 KiB.
- **Polling** is bounded and ends with the track: 30 s while the station lists songs and the stream names none, 10 min otherwise; exponential backoff from 30 s to 10 min on failure; none for a station TuneIn does not know or once the stream names the song itself.
- **The song's cover** is a catalogue search at Apple (`amp-api.music.apple.com`); its artwork uses the existing cache, so no new image host is allowed.
- **Parsing:** TuneIn's JSON into a fixed struct; every field reaches the UI as plain text. The website TuneIn lists is kept only if it is `http` or `https` without user info and opens in the system browser on a click (`OpenURL`), never in the app. A stream's ICY text is split at " - " and never interpreted. `wireString` (`internal/mpris/server.go`) makes every MPRIS Metadata string one D-Bus can carry: NUL bytes dropped, invalid UTF-8 becomes U+FFFD (a NUL or bad UTF-8 in a station title otherwise made godbus drop every `PropertiesChanged` that carried `Metadata`).
- **Not a listen:** the queue item is the station; the song on air is display and MPRIS metadata, never reported as Apple play activity, recorded in history or scrobbled (`internal/scrobble/track.go`).

**Tests.** `internal/tunein`: `TestStationID`, `TestParseDescribe`, `TestDescribe`, `TestWatch…`; `internal/playback/native`: `TestBroadcastTuneIn`, `TestBroadcastOnAirWhenHeard`, `TestMatchArt`; `internal/playback/broadcast`: `TestOnAirOfTitle`; `internal/mpris`: `TestStreamMetadataTheBusCannotCarry`.

**Residual risks.**

- TuneIn sees the user's IP and which of its stations they play (as it does when Apple's playlist makes Sona fetch TuneIn's PLS). The catalogue search tells Apple which song is on air, with the account's token. Private mode stops neither (it keeps plays out of history and scrobblers; these are reads).
- `Describe.ashx` is TuneIn's long-public OPML endpoint, not a documented API; if withdrawn the profile and TuneIn's song disappear and the stream's own metadata remains.
- The cover can be wrong only if the catalogue holds a different song with the same title and artist.

### Local broadcaster streams

**What it does.** A local broadcaster (Capital, KISS, TuneIn's stations) plays from one clear URL Apple's `/v1/play/assets` names, often plain `http`: an HLS playlist, a PLS or M3U playlist, or a Shoutcast/Icecast stream. The parent fetches it (`internal/playback/broadcast`, `native/broadcast.go`; `docs/architecture.md`, "Parent and child"). The URL, the playlists it leads to and the redirects are chosen by the broadcaster, or by anyone on the path of a plain `http` request.

**Threats.**

- A hostile playlist, redirect or HLS list makes Sona send GETs to `127.0.0.1`, a router, a LAN machine or `169.254.169.254` (blind, but a browser-like request reaches services a web page could not).
- A small playlist names tens of thousands of entries, so one play sends that many requests.
- DNS rebinding: public when checked, private when dialled.

**Controls** (`broadcast/guard.go`, `broadcast.go`; `native.Engine.streamHTTP`).

- **One client for everything.** `broadcast.NewClient` is the engine's stream client: playlists, nested playlists, HLS playlists and segments, the first request and every reconnect (`session.hc`).
- **The dial is checked, not the URL.** The transport's `net.Dialer.Control` runs on the IP about to be connected to (after DNS, for every redirect and rebinding answer) and refuses: loopback (`127.0.0.0/8`, `::1`); private (RFC 1918, `fc00::/7`); link-local (`169.254.0.0/16`, which holds cloud metadata, and `fe80::/10`); unspecified (`0.0.0.0/8`, `::`), multicast, reserved (`240.0.0.0/4`, broadcast), carrier-grade NAT (`100.64.0.0/10`), `192.0.0.0/24`, `198.18.0.0/15`. An IPv4 address inside an IPv6 one (`::ffff:a.b.c.d`, NAT64 `64:ff9b::/96`) is judged as the IPv4 address.
- **Redirects:** at most 5, only to `http` or `https`, never from `https` to `http`.
- **Playlists:** only the first 16 entries are tried and the nth waits `(n-1) × 100 ms` (up to 1 s); nesting stays at 3 levels.
- **No environment proxy:** a proxy would be the host dialled and would fetch the target past the check. `HTTP_PROXY`/`HTTPS_PROXY` do not apply to broadcaster streams (Apple's own requests are unchanged).
- Requests carry no Apple credential; TuneIn's profile fetch is a separate fixed-host client.
- Tests serve from `httptest` on loopback by giving the engine a client without the guard (`Engine.streamHTTP`); production never does.

**Tests.** `internal/playback/broadcast`: `TestDialControl` (each range, IPv4-mapped and NAT64 forms), `TestClientRefusesLoopback`, `TestBroadcasterCannotAimRequestsAtPrivateAddresses` (a PLS, an M3U, an HLS playlist and a redirect naming another server: the target gets no GET), `TestRedirectCap`, `TestCheckRedirect`, `TestPlaylistEntryCap`, `TestPlaylistEntryBackoff`; `internal/playback/native`: `TestEngineStreamClientRefusesLoopback`.

**Residual risks.**

- A broadcaster can still make Sona fetch from any public address, and an `http` stream can be read or altered on the path. Only audio is played; nothing is executed.
- A user who reaches the internet only through a proxy cannot play broadcaster streams; the guard is not relaxed for them.
- A station on a private address (a LAN radio) is refused by design.

### WebAssembly add-ons

**What it does.** An add-on whose manifest says `runtime: "wasm"` (`site/src/content/docs/reference/addons.md`) is a module Sona runs **inside its own process** on [wazero](https://github.com/tetratelabs/wazero) (pure Go, no cgo) in `internal/addons` (`wasm.go`, `wasmfs.go`, `wasmcache.go`, `module.go`). It speaks protocol v2 over WASI standard input and output. The supervisor (`services/addons.go`) starts it after first paint on its own goroutine.

**Why it needs no OS sandbox.** The OS sandbox takes rights from a program the OS runs with the user's. A module has none to take: the only way out is a host function Sona defines. Sona gives it WASI preview 1 over its standard streams, the clock, random bytes, its arguments, a small environment and one folder; preview 1 has no function for a socket, a process or the host's environment.

**Threats and controls.**

| Threat | Control | Test |
| --- | --- | --- |
| Reads or writes a user file | No folder is preopened but the add-on's own data folder; `..` and absolute paths are refused by the runtime | `TestWasmReachesOnlyItsDataFolder` |
| Escapes the data folder through a link | wazero's directory mount follows links and lets the module create one (`path_symlink`), so Sona mounts `confinedFS`: it refuses any path through a link and every `symlink` | `TestWasmReachesOnlyItsDataFolder` (pre-existing links to a file and a folder, and one it tries to make) |
| Reaches the network | WASI preview 1 has no sockets. A manifest asking `wasm` and `network` is refused (`bad_permission`) | `TestManifestRuntime`, `TestWasmAddonRefusals` |
| Reads the host's environment or paths | The environment is the allowlist minus variables naming host paths (`HOME`, `PATH`, `TMPDIR`); tokens, keys and bus addresses never reach it | `TestWasmEnvironmentIsTheAllowlist` |
| Spins | CPU budget of a quarter of a core with a 5 s burst, counted from the module's running time between WASI calls (waiting costs nothing); stopped at its next loop or call (`WithCloseOnContextDone`) | `TestWasmRunawayCPUIsStopped`, `TestWasmAddonRunawayIsStoppedAndLogged` |
| Takes Sona's memory | 64 MiB of linear memory per module; growth past it fails | `TestWasmMemoryIsCapped` |
| Does not leave when asked | `shutdown`, end of input, one second, then a kill that stops it at its next loop or call and frees a read or write it waits in | `TestWasmStopKillsADeafModule`, `TestWasmAddonStopsAtQuit` |
| File swapped after the check | The module is read once from the open file (a regular file of the user's, not writable by others, inside the folder, at most 32 MiB) and those bytes are compiled. `sona addons dev` does the same everywhere | `TestDevRunsAWasmAddon`, `TestDevWasmRunsWhereNativeCannot` |
| Compiled-code cache poisoned | It is machine code Sona loads and wazero checks only a CRC. The folder is Sona's own (cache directory, mode 0700, outside every add-on's reach); an entry or folder that isn't the user's or that others can write drops the whole cache; kept to 256 MiB | `TestWasmCache` |
| Floods Sona with frames | The session's limits, as native: 1 MiB a frame, 256 unread frames, call rates (`site/src/content/docs/reference/addons.md`, "Limits") | |

**Residual risks.**

- **It runs in Sona's address space.** A bug in wazero's compiler or Go's runtime that a module can trigger is code execution in a process that holds the user's tokens. Accepted because wazero is pure Go (memory safe apart from the machine code it emits), fuzzed by its authors, pinned and updated through Renovate; a module comes only from the user's own folder after approval; and a module has no network, so it can send what it learns nowhere but into Sona's own answers.
- **Resources are shared.** Caps are per module; there is no total across add-ons, and compiling a large module takes up to two cores for a few seconds, once.
- **The CPU budget is wall time between host calls**, not a CPU-time counter: a paused or overloaded machine can charge a module for time it didn't run (a long pause is clamped to a few ticks).
- **Same trust as native for the user:** a module answers the user's invokes and may show a link, which opens only after a click.

### The item inspector

**What it does.** **Inspect** in an item's menu (`internal/ui/features/inspect`, `services/inspect.go`) shows what Sona mapped for a song, album, playlist, artist, station or music video, the response Go's catalogue cache holds for it, its library row and what an add-on is sent for it ("What an add-on gets": the `invoke` target and, for a song, the `now-playing` track). A release build has it behind **Settings → Diagnostics → Developer tools** (off by default, saved as `developerTools`); a development build always. MyGo's own element inspector (F12) stays out of release builds.

**Threat model.** It exposes the user's own item data (names, IDs, artwork URLs, cached catalogue responses) that they could read in the app anyway, and runs only when the person turns it on. The panel makes no request; its copy buttons write to the clipboard on a click.

| Threat | Control | Test |
| --- | --- | --- |
| A token or credential appears in the panel | Every text passes `logging.Redact` (`redactedJSON`, the cache key). The cache holds response bodies only, never a request, so there is no header to show | `TestInspectShowsIDsArtworkAndTheCachedAppleResource` |
| The UI reaches Apple through it | Raw data comes from `catalog.Catalog.Raw`, a cache read that never asks Apple; the UI holds no token | `internal/catalog` `Raw` reads `GetCache` only |
| A release build shows it unasked | The action is registered only while `DeveloperTools` is on (or in a development build); turning it off unregisters it at once | `TestReleaseBuildOffersInspectOnlyWhileTheSettingIsOn`, `TestDevelopmentBuildOffersInspectWhateverTheSettingSays` |
| A settings import turns it on | An export carries the setting like any preference; an import runs no code and the worst it does is add a menu entry that reads the user's own data | `TestDeveloperToolsIsOffByDefaultAndTravelsInAnExport` |
| "What an add-on gets" misleads | It is built by the protocol's own code (`AddonTargetOf`, `invokeTarget`, `track`, `cli.AddonEventData`), and the section says add-ons never see private listens or previews | `TestInspectShowsTheTargetAnAddonReceivesAndTheNowPlayingTrack`, `TestWhatAnAddonGetsIsTheProtocolsJSONForTheItem` |

**Residual risks.** Someone with the user's session can turn the setting on and read cached item data; they already have the settings file and database. `InspectService.Inspect` itself does not check the setting: the UI is its only caller, no add-on, command line or other process can reach it.

### Sona's own add-ons

**What it does.** Sona's Last.fm, ListenBrainz and Discord integrations are bundled add-ons (`site/src/content/docs/reference/addons.md`, "Bundled add-ons"): `sona --addon <id>`, Sona's own signed executable run by the supervisor over protocol v2, registered in code and never read from `<config>`. Last.fm and ListenBrainz do their HTTP in their add-ons, including Last.fm's browser approval; Sona keeps the pipeline (tracker, private filter, persistent queue, backoff) and the stored sign-in, and sends the add-on only listens that passed the filter, as `scrobble.*` requests.

| Threat | Control | Test |
| --- | --- | --- |
| A private listen or preview reaches a service | One host-side filter, `privatemode.Mode.Hidden`, decides before the queue: a hidden listen is never queued, so never a request to the add-on | `TestScrobbleListenBrainzNeverSeesAPrivateListen`, `TestTrackerSkipsPrivateListens` |
| A third-party add-on is sent a `scrobble.*` request (with the credential) | `Session.Request` refuses any session the supervisor did not mark bundled (from the registry in code); the method must be one of four fixed names | `TestHostRequestsAreBundledOnly`, `TestAddonsRequestReachesABundledAddon` |
| A user folder takes a bundled ID | The scanner refuses a folder that claims a reserved ID; the registry is the only source of the manifest and program | `TestAddonsUserFolderCannotClaimABundledID` |
| The add-on names a page to open that is not a web page | Sona opens only an `http` or `https` address without user name; anything else fails the connection | `TestAddonScrobblerRefusesAnApprovalPageThatIsNotAWebAddress` |
| The sign-in leaks through environment, log or error | It is in the keyring item `addon.<id>`, crosses the channel only in the `credential` of the request that needs it; the environment is an allowlist (plus proxy and certificate variables, and the loader's `LD_LIBRARY_PATH` for bundled add-ons only); an error frame carries a fixed message, never the cause's text | `TestEnvironmentIsAnAllowlist`, `TestEnvironmentGivesBundledAddonsTheLoaderPath`, `TestListenBrainzAddonAnswersInCodes` |
| A development override points the add-on at another host | The base-URL variables exist only in a `dev` build, are passed to bundled add-ons only, and are taken only for a loopback address | `endpoints_dev.go` |
| The Last.fm approval token is read from the browser's command line by another local user | The browser is given a one-use loopback link, not Last.fm's page (see below) | `TestLastFMApprovalTokenIsNotOnTheBrowsersCommandLine`, `TestApprovalLinkWorksOnce` |

**The Last.fm approval link** (`internal/services/scrobble_link.go`, `scrobble.go`; `internal/auth/mut/peer.go`). `approveLastFM` does not open the page the add-on names. It starts `approvalLink`, a loopback HTTP server on a random `127.0.0.1` port serving one path (`/lastfm/<130 random bits>`), and gives the system that address. Last.fm's page, with its token, is only the `Location` of the link's redirect, which the user's browser follows: the token is never in an argv (readable by other users in `/proc/<pid>/cmdline`).

- Linux: the listener is `mut.OwnerOnly` (the loopback sign-in's owner check): connections another user owns are dropped.
- Single use: the first load redirects, a second gets 410. If someone else loaded it first, the user's browser is refused and they connect again, rather than Sona silently connecting to another account.
- Only `GET` of the exact path with `Host` equal to the listener's address is answered (anything else 404); answers are `no-store` with `Referrer-Policy: no-referrer`.
- The server closes when the connect succeeds, fails, times out (10 minutes) or is cancelled. If it cannot start the connect fails; it never falls back to putting the token on the command line.
- Tests: `TestApprovalLinkIsClosedWhenTheApprovalEnds`, `TestOwnerListenerDropsOtherUsers`.

**Residual risks.**

- A bundled add-on holds the user's sign-in and the network, and has the user's rights where the sandbox can't be set up (see "Native add-ons"). It is Sona's own signed code: the risk is a flaw in it, as in the rest of Sona.
- One Sona-sized process runs per integration in use, only while its account is connected (or a connect flow holds a lease).
- On macOS and Windows the owner check for the approval link is not implemented. macOS refuses another user's `KERN_PROCARGS2`; Windows does not show another user's command line to a standard user. If the link did leak, the one-use rule turns the race into a refused browser, not a stolen token.
- The token still travels in the browser's own address after the redirect (history, a synced browser), and Last.fm's page shows it in its address bar.
- A browser in a different network namespace cannot reach the link; Flatpak and Snap browsers share the host's, and their sockets carry the user's uid.

### Loopback sign-in

**What it does.** The system-browser sign-in (`docs/auth.md`, "How the loopback flow works" to "Loopback server security") runs a one-attempt HTTP server on `127.0.0.1` that receives Apple's redirect (`internal/auth/mut/loopback.go`, `peer.go`, `peer_linux.go`; `internal/auth/manager.go`).

**Threats.**

- The nonce is in the URL handed to the browser, so another local user can read it from `/proc/<pid>/cmdline` (unless `/proc` has `hidepid`) and POST their own token to `/auth/<nonce>/complete` first: Sona signs in to their account.
- Login CSRF: a page in the victim's browser navigates it to `/auth/<nonce>/callback#<attacker's token>`; the callback page posts that fragment and the same-origin cookie is sent.

**Controls.**

| Control | Rule |
| --- | --- |
| Socket owner (Linux) | The listener looks up each connection's client socket in `/proc/net/tcp` and `tcp6` and drops it, unanswered, unless Sona's uid owns it or the socket is not found. This is what closes the other-user attack: a cookie alone would not, because a process that reads the URL can load `/start` and post `/complete` before the browser starts |
| Single-use start links | Each link carries a ticket (`/auth/<nonce>/start?t=<ticket>`) and works once. A second load ends the attempt (`mut.ErrStartReused`). The UI asks Go for a new link (`AuthService.SignInLink`) instead of reusing one |
| Cookie `sona_signin` | 256 random bits, never in a URL; host-only, `Path=/auth/<nonce>/`, `HttpOnly`, `SameSite=Strict`, `Max-Age` = the rest of the attempt. `/complete` is 403 without it (constant-time compare). No `Secure` or `__Host-` (both need https) |
| Callback state | A 256-bit `state` is a path segment of the `referrer` Sona gives Apple (`/auth/<nonce>/callback/<state>`), in no start link, cookie or argv. `GET /callback/<state>` serves the page only for the right state (constant-time; anything else 404 and the body never contains the state). The page strips the state from the address bar (`history.replaceState`) and posts `{fragment, state}`; `POST /complete` needs the state as well as the cookie (403 otherwise, and the attempt keeps waiting). The page has `Referrer-Policy: no-referrer` and loads nothing. A foreign fragment is useless without the state, which only Apple's redirect holds |
| End of attempt | Success, failure, timeout, cancel or a replayed link: every start link and `/complete` answer 410, the server shuts down, a successful `/complete` deletes the cookie |
| `SameSite=Strict` is enough | Apple's redirect to `/callback` is cross-site and carries no cookie, but `/callback` receives only the page request (the token stays in the fragment); the callback page's same-origin `fetch` to `/complete` sends the cookie |

**Tests.**

- `internal/auth/mut`: `TestCompleteRequiresTheStartCookie`, `TestStartLinkWorksOnceAndAReplayEndsTheAttempt`, `TestHappyPathWithCookieJar`, `TestSocketUIDFindsTheClientRow`, `TestOwnerListenerDropsOtherUsers` (the real lookup), and for the state `TestCompleteRequiresTheCallbackState`, `TestCallbackPageNeedsTheState`, `TestStartPageRedirectsToAppleWithCallbackReferrer`.
- `internal/auth`: `TestReplayedStartLinkEndsSignIn`, `TestLoopbackSignIn`.
- The live check that Apple returns to the full `referrer` path is a maintainer procedure (`docs/auth.md`, "Maintainer check"). If Apple dropped the path, the sign-in fails closed (404 page, timeout).

**Residual risks.**

- macOS has no socket-owner check: other users cannot read a process's arguments (`KERN_PROCARGS2` is refused across users) and `open` hands the URL to the browser through Launch Services; the cookie binding still applies. Windows has neither the owner check nor a security review of its loopback sign-in.
- Cookies are not isolated by port. A same-user process can read Sona's state anyway, so this matters only for another user, whom the Linux check keeps off Sona's port.
- Where the owner check is missing, another user who reads the URL can load a start link to end the attempt: a denial of service only. The native sign-in is unaffected.
- A browser in a different network namespace cannot reach `127.0.0.1:<port>`. Flatpak and Snap browsers share the host's, and their sockets carry the user's uid.

### Credential storage

**What it does.** Secrets (the Music User Token, the scrobblers' and Musixmatch's tokens) live in the system keyring with a 0600 file fallback (`internal/auth/store`; `docs/auth.md`, "Storage").

**macOS controls** (`internal/auth/store/keyring_darwin.go`). A keychain item is trusted to the program that creates it. go-keyring's macOS backend runs `/usr/bin/security`, so its items let that program, which any program can run, read the secret without a prompt.

- `store.SystemKeyring` calls Security.framework itself (`SecItemAdd`, `SecItemCopyMatching`, `SecItemUpdate`, `SecItemDelete`, through purego), so only Sona's executable may read Sona's items without a prompt. go-keyring stays on Linux and Windows.
- Sona's items carry the creator code `Sona`. An item for `sona`/`<key>` without it is go-keyring's: `Get` reads it through `/usr/bin/security` (its owner), deletes it and stores the secret in an item Sona creates; `Set` and `Delete` remove it too. None of this prompts.
- `Set` updates Sona's item in place, which keeps its access list. An item this build may read but not delete (the user chose Allow, not Always Allow, after an update) is overwritten with a tombstone by `Delete`, which reads as no item, so signing out still removes the token.
- The CDM host child is the same executable, so its Seatbelt profile still denies the keychain's Mach services.

Linux's Secret Service and Windows' Credential Manager have no per-program check.

**Tests** (`keyring_darwin_test.go`, macOS only, each on a throwaway keychain with interaction off so a prompt fails the test): `TestKeychainItemTrustsOnlySona` (after `Set` the only application that may read the secret is the test binary, per `security dump-keychain -a`), `TestKeychainMovesGoKeyringItems`, `TestKeychainSetAndDeleteReplaceGoKeyringItems`, `TestKeychainDeleteTombstonesAnItemItMayNotDelete`, `TestKeychainRoundTrip`.

**Residual risks.**

- Sona is signed ad hoc, so the keychain trusts one build's code hash and the first read after an update makes macOS ask. Always Allow adds the new build; Deny leaves the items unreadable to it and Sona falls back to the 0600 file as when the keyring is unavailable, and the user signs in again. A stable signing identity would end the prompts.
- Any program can still replace an item's secret (its `encrypt` authorisation is open to all, as for every item), though not read it.
- A go-keyring item stays readable by any program until Sona first starts after the update that moves it.

### Diagnostics bundle

**What it does.** Settings → Diagnostics → Copy diagnostics builds a report meant for pasting into a public issue (`internal/diag`, `internal/config/diagnostics.go`, `internal/services/system_bundle.go`, `internal/logging/redact.go`).

**Threats.** Credentials, the person's location, device names, listening history and personal recommendation IDs end up in a public issue. A catalogue ID resolves to a title on Apple's public API.

**Controls.**

- **Build credentials.** Sona's Last.fm key and secret and Discord application ID are compiled in with `-ldflags -X`. `logging.Redact` replaces an attribute named `-ldflags` whole with `[REDACTED]` and, in free text, a quoted or bare `-ldflags` value and the value of every linker `-X name=value`. Every string of the bundle passes `logging.Redact` and the log tail's JSON keys pass `logging.SensitiveKey`, as read from disk, so a log an older build wrote is scrubbed. Release builds use `-trimpath` (no `-ldflags` in the build info); development builds (`cmd/devloop`) do not compile the credentials in and read the variables at run time (`internal/scrobble/lastfm.go`, `internal/discord/discord.go`; `.env` is loaded into the app's environment only, never `go build`'s, and only names are logged). `build/ldflags.sh` reads the credentials from the environment so no command line holds them; devenv's `build` and CI's builds (no `-trimpath`) pass `--no-credentials`.
- **Settings.** The bundle's Settings section is `config.ForDiagnostics`: it leaves out `concerts.city`, `sidebar.openFolders`, `audio.outputDevice` and every add-on's `values`, lists what it dropped under `_withheld`, and keeps what a report needs (theme, quality, equaliser, crossfade, shortcuts, integrations, which add-ons are enabled and their grants).
- **Anonymiser.** Sections, crash output and every log line pass one `anonymiser` made for the bundle, with a random 32-byte key thrown away with it. It works by what a value is, not by the messages that carry it:
  - *Log attributes.* A JSON log line is parsed (key order kept). `classify` names the keys that can identify content or a person; their string values become pseudonyms (`id~3fa2ab`: the first three bytes of an HMAC-SHA-256 under the bundle's key; one value has one pseudonym in a bundle and another in the next). Keys: content IDs (`id`, `ids`, `song`, `album`, `artist`, `playlist`, `station`, `shelf`, `key`, `item`, `folder`, `catalog*`, `library*`, anything ending in `id`), what the person typed or sees (`title`, `name`, `term`, `query`, `events`, `body`), who they are (`user`, `account`, `email`, `dsid`) and hardware (`device`, `sink`). Route keys keep the page type and mask the IDs (`/playlist/{id}`); URL and path keys go through the rules below. Numbers, booleans and nulls are never changed. A key that names a secret (`logging.SensitiveKey`) becomes `[REDACTED]`.
  - *Every string.* Apple IDs (`i.`, `l.`, `p.`, `pl.`, `pl.u-`, `mv.`, `ra.`, `sp.`, `r.`) and bare numbers of six or more digits after a word naming them become pseudonyms (an ID-shaped token needs a digit or a capital after its first character, so `r.go` in a stack stays readable). Every `http(s)` URL loses query, fragment and user info; on Apple's hosts the IDs, slugs and hashes of the path become `{id}`; on `music.apple.com` only storefront and page type stay; other hosts keep the host and first path segment. Paths below `~/Music`, `~/Documents`, `~/Downloads` and other personal folders become `~/Music/{path}`; a media or lyrics file path anywhere becomes `{path}.m4a`; another user's home becomes `~`.
  - *Sections.* Strings pass the string pass; a route-valued key (`startPage`) keeps its page type; library counts, storefront and add-on IDs stay.
- **Keeping it honest.** `TestEveryLogAttributeIsAudited` parses every log call under `internal/` and `cmd/` and fails for a literal attribute key that `classify` does not anonymise and `keptLogKeys` (counts, sizes, durations, flags, codes, versions, names of Sona's own parts) does not list. `docs/architecture.md` ("Diagnostics and crashes") says how to choose a log key. The guide (`guide/settings.md`, `guide/troubleshooting.md`) and the "Diagnostics copied" toast state what is removed, replaced and kept.

**Tests.** `internal/diag`: `TestBundleAnonymisesTheLogTail`, `TestPseudonymsAreStableWithinABundleAndDifferBetweenBundles`, `TestStringPass`, `TestClassify`, `TestEveryLogAttributeIsAudited`, `TestKeptLogKeysAreNotAnonymised`, `TestBundleScrubsBuildCredentialsFromOldLogs`. Elsewhere: `TestRedactBuildFlagsInText` (`internal/logging`), `TestForDiagnosticsWithholdsWhereThePersonIs`, `TestDiagnosticsBundleSettingsLeaveOutLocation`.

**Residual risks.**

- The bundle still shows what the person did and when: line order, times, durations, counts. It says some song failed twice and when, not which.
- Free text can hold something no rule names (a title in an error built by another library, a playlist name Sona never logs as an attribute): the string pass knows IDs, URLs, paths and e-mail addresses, not titles. The guide asks the person to check the report before pasting.
- Pseudonyms of one bundle compare with each other (their purpose). Three bytes of an HMAC under a key that is not in the bundle cannot be reversed or matched against a list of IDs, but two different values of one bundle can rarely share one.
- Library counts, storefront and add-on IDs stay; they are coarse or public. An add-on installed from a folder shows the ID in its manifest. A JSON-number ID (none today) is kept as a count would be.
- Attributes that reach a log call as a variable list (`cdmhost/host.go` forwarding the host's log lines, `ui/app/motion.go`) are not seen by the audit test; `classify` applies to them in the bundle at run time.

### Untrusted media parsers and limits

**What it does.** Sona parses bytes from CDNs and Apple's API in the parent and the CDM host child. The parsers run in goroutines nothing recovers, and Go cannot recover from running out of memory, so one crafted response must never panic or allocate by a declared size.

**Rules.**

- Bounds checks compare a size with the remaining length by subtraction, never by adding to a position that can wrap.
- A declared count or length is capped before it allocates.
- Fixed allow-lists are re-checked on every redirect.

| Parser | Limit | Test |
| --- | --- | --- |
| Artwork format (`internal/artwork/image.go`, `artwork.go`, `color.go`) | Bytes are recognised by magic number and decoded with `image/jpeg` or `image/png` directly, never through the `image` registry; anything else is `artwork.ErrFormat` and is not cached. TIFF, BMP, WebP, GIF and the `imaging` library are not linked (a crafted TIFF crashes `imaging`, which has no fix). Resampling, blur and colour adjustments are Sona's own code | `TestDecodeAcceptsOnlyJPEGAndPNG`, `TestTIFFSourceRejected`, `TestPNGSource` |
| Artwork size | `checkPixels` refuses a header with no area or more than `MaxSourcePixels` (40 million, the cover bound) with `ErrTooManyPixels`, right after reading the header in `fetch` (so it is never stored) and in `decodeImage` before any decoder allocates (so a bomb cached earlier fails with an error, not an out-of-memory crash). The download is capped at 16 MiB | `TestSourcePixelLimit` |
| fMP4 (`internal/playback/fmp4/init.go`, `fragment.go`) | `ParseInit` errors on an empty `stsd` entry list; `parseAux` rejects an offset or base beyond the fragment and compares each entry size against the remaining length by subtraction; at most 65536 samples per fragment (`maxSamples`) and a zero-size sample is an error | `TestParseInitEmptyStsdEntryList`, `TestParseFragmentWrappingSaioOffset`, `TestParseFragmentBoundsSampleCount`, `TestParseFragmentRejectsEmptySamples` |
| Motion artwork remuxer (`internal/motion/remux.go`) | A `tfhd` base beyond the source is a bad `tfhd` and the sample check is `int64(size) > len(src)-pos`; `flatten` refuses a stream whose frames together exceed its files (`mp4: frames overlap`) before `write` allocates; copied boxes are written with their size spelled out (`box.sized`; a size-0 box would swallow the sample table after it) | `TestFlattenHugeBaseDataOffset`, `TestFlattenRefusesOverlappingFrames`, `TestFlattenSpellsOutTheSizeOfCopiedBoxes` |
| Motion artwork fetch (`internal/motion/motion.go`) | `New` copies the HTTP client and sets `CheckRedirect` to re-run the host allow-list on every hop (at most 5); `appleMedia` rejects user info and any port but 443 | `TestRedirectLeavingAllowList`, `TestAppleMedia` |
| Media fetch (`native/media.go`) | One fetched resource is at most 64 MiB (`maxFetchBytes`): a larger `#EXT-X-BYTERANGE` fails before any request, a larger `Content-Length` before the body is read, a body without a length through a limit of the cap plus one. `errTooLarge` is not retried | `TestFetchRefusesHugeDeclaredLengths` |
| Upload (`native/upload.go`) | A file held in memory is at most 2 GiB (`maxUploadBytes`), for a declared length and for a body without one | `TestDownloadRefusesHugeContentLength` |

**Residual risks.** Motion artwork is decoded in the UI process with the user's rights (see "Windows sandbox"). Fuzzing covers the parsers; see "Fuzzing".

### Local inputs: settings import, MPRIS and the `sona` command

| Input | Control | Test |
| --- | --- | --- |
| Settings import (`internal/config/transfer.go`) | `Import.Apply` decodes the document over a copy of the current settings and then restores every local field from the current settings (`keepLocal`), so no raw-key filtering is involved and a key spelled in any case (`encoding/json` matches case-insensitively) cannot land in a local field. `localKeys` only keeps local keys out of an export. There is no `CDMPath` setting: Sona loads only the CDM it downloaded itself | `TestImportIgnoresLocalKeysInAnySpelling` |
| MPRIS `Volume` | `Set Volume` rejects NaN and ±Inf with `InvalidArgs`; `playback.ClampVolume` (NaN → 0) is used by `VolumeGain` and `Coordinator.SetVolume`; `config.Settings.Normalized` clamps the same way (Go's `min`/`max` pass NaN through) | `TestMethodsReachPlayer`, `TestSetVolumeNaN`, `TestVolumeGainClamps` |
| MPRIS metadata | `wireString` makes every string one D-Bus can carry (see "TuneIn metadata") | `TestStreamMetadataTheBusCannotCarry` |
| The `sona` command's text output (`internal/cli/plain.go`, `run.go`, `lyrics.go`) | Titles, lyrics (community-sourced) and service messages could carry terminal escapes (window title, OSC 8 links, OSC 52 clipboard writes). `plain` returns a deep copy of a result with every string through `TerminalSafe` (the filter `addons dev` uses: escape sequences, 7-bit and 8-bit, removed whole; other control, format and bidirectional characters and line breaks become a space; invalid UTF-8 becomes U+FFFD), walking structs, slices, maps and pointers by reflection so a new field is covered. Applied in `decodeText`, `writeStatus`, `writeLyricsNow` and `Env.write` (every error line). `--json` is the data as received (JSON escapes control characters); a `--format` template's own text is the user's and printed as written | `TestTextOutputHasNoTerminalControls`, `TestFollowedLyricsLineHasNoTerminalControls`, `TestJSONOutputIsNotChanged`, `TestPlainCopiesAndLeavesTheOriginal` |

### Secret scanning

**What it does.** A workflow scans the repository for leaked secrets (`.github/workflows/secret-scan.yml`, on pull requests and pushes to `main`, read-only token, no secrets).

**Threats.** A credential committed to a public repository: in a commit, a branch, a tag or a pull request's text.

**Controls.**

- **The guard.** gitleaks 8.30.1 from its release, checked against the release's SHA-256. It scans every commit of every branch and tag (a pull request's commits included), then the pull request's title and body (read from the event payload, since a step's `env:` is printed in the log). The public log shows each finding's rule, commit, file and line only, as an annotation: gitleaks' own output prints the rest of the line even with `--redact`.
- **Rules.** `.gitleaks.toml` adds these to gitleaks' defaults:

  | Rule | Catches |
  | --- | --- |
  | `jwt-segment` | A JWT's header segment and dot, so also a developer token split across string literals |
  | `apple-music-user-token` | A long token assigned to, or sent as, `Music-User-Token`, `media-user-token` or `MUSIC_USER_TOKEN` |
  | `long-base64-token` | A base64 run of 150+ characters with high entropy (a MUT without its name) |
  | `lastfm-api-credential` | 32 hex characters next to a Last.fm key or secret name |
  | `discord-client-id` | Replaces the default rule (18 digits only); Discord IDs have 17 to 20 |
  | `secret-file` | `.env`, `.env.*`, `.p8`, `.p12`, `.pfx`, `.pem`, `.key`, keystores, SSH keys, by name |

- **Allowlist.** Each entry is commented and tied to its file: the fake developer tokens in `internal/logging/logging_test.go` and `internal/diag/diag_test.go` (their two exact payloads), the fake Discord ID in `logging_test.go`, the SRP vectors (`internal/auth/appleid/testdata/srp_vectors.json`), and Renovate's `<!--renovate-debug:…-->` comment in `pull-request.md` (only a base64 run that opens as Renovate's JSON, `{"createdInVer"`).
- **After changing a rule,** check it against planted fakes on a branch you never push. All must be found: a one-line and a split developer token; a MUT in a header map; a Last.fm secret; a Discord ID; a `.p8` key; a `.env.production`; a fixture's fake payload copied to another file; a new token added to an allowlisted file.

Run it locally:

```sh
# all local branches
nix run nixpkgs#gitleaks -- git --config .gitleaks.toml --redact .
# the working tree, uncommitted files included
nix run nixpkgs#gitleaks -- dir --config .gitleaks.toml --redact .
```

**Residual risks.**

- A secret pushed in any commit, even one later amended, force-pushed or squashed away, stays fetchable from GitHub by its SHA and through its pull request. If the scan fires, rotate the credential first; removing the commit comes second.
- Pull request and issue text and Actions logs can't be rewritten with the history. Titles and bodies are scanned; comments are not.
- A pull request can change `.gitleaks.toml` itself; changes to it need the maintainer's review.
- Shapes the rules can't recognise (a token split into short pieces, encoded differently, or under an unrelated name) pass.

### Vulnerability scanning

CI runs `govulncheck` (pinned in `go.mod` as a `tool`) over every package with `-tags sqlite_fts5`, in the "Vulnerability scan" job (`.github/workflows/ci.yml`), on pull requests, the nightly and releases.

- Only a **reachable** vulnerability (a symbol the code calls, directly or through another package) fails the job; `-show verbose` lists the imported but uncalled ones. The standard library counts at the release `go.mod` names.
- It does not run on a push to `main`, so a newly published advisory can't fail a merge that already passed; the next pull request, the nightly and the next release turn red until the fix lands. The fix is the release the finding names; there is no allowlist.
- The scan is the host build; Windows- and macOS-only files are type-checked, not scanned. Dependabot alerts cover the `site/` npm tree.
- Residual: the database lists only known, reported vulnerabilities, and a reachable call through reflection or a plugin can be missed. The CI log is public and shows each finding with its call stacks, as the advisory already is.

### Fuzzing

**What it does.** The parsers that read untrusted bytes have Go fuzz targets (`site/src/content/docs/contributing/test-reference.md`, "Fuzzing", lists each with what it asserts): the CDM's manifest and CRX3 parsers (`internal/playback/cdm`), the fMP4 and CENC parser (`internal/playback/fmp4`), HLS playlists (`internal/playback/hls`), the motion-artwork remuxer and its playlists (`internal/motion`), the artwork decoder with its pixel limit and the cover-upload check (`internal/artwork`), plus the data parsers (lyrics, Apple's decoders, the settings import, update archives and manifests, the diagnostics bundle). Seeds run in every `go test`; `.github/workflows/fuzz.yml` searches for new inputs, two minutes a target, every week.

**Threats.** A parser bug that whoever controls a response (a compromised CDN, a broken TLS session, a crafted file) can reach: a panic in a goroutine nothing recovers, an allocation sized by a declared count or dimension, a number that wraps.

**Controls.**

- **A target asserts the parser's invariants**, not only that it returns: bounds relative to the input (the remuxer's output, a fragment's samples, the allocation a refused image header costs), offsets and slices within the buffer, counts consistent with sizes, durations and ranges that do not wrap, a round trip where the package has a writer.
- **Seeds are the known shapes.** Each advisory's input is a seed of its parser's target (`wrapping-saio-x52q`, `sample-count-q88j`, `huge-base-data-offset-587h`, `png-bomb-40000-v66p`), so a regression fails `go test` at once; every input a target has found is kept as a seed with its fix.
- **The weekly job finds the rest.** A failing target fails its job and keeps the input as an artifact for 14 days; it opens no issue, because a reachable crasher is a vulnerability, reported privately ([SECURITY.md](../SECURITY.md)) before the input is committed (`site/src/content/docs/contributing/test-reference.md`, "When a target finds something"; `docs/maintainers/ci-workflows.md`).

**Residual risks.** Two minutes a target a week is a floor; a bug that needs a structure the fuzzer does not build (a large valid file, a long sequence of boxes that must agree) may take many runs. The artwork targets decode only pictures up to 4 megapixels, so the refusal of a header over the 40-megapixel limit is checked and decoding between the two sizes is not. Code that is not Go (the Widevine CDM, GStreamer, WebKit) is not fuzzed here. A failing run's log in a public repository shows its failure message, which can quote values of the input.

### Updates

**What it does.** `internal/update` and `internal/services/updates.go` find a newer release and, on macOS and Windows, install it (`docs/architecture.md`, "Updates"). It makes anonymous GETs with a fixed User-Agent and no cookies or identifiers to `github.com` (the release's files and `releases.atom`) and, for a release published without `release.json` only, `api.github.com`.

**Threats.**

- Whoever can publish or replace release assets without the signing key (a `contents: write` token, a compromise of GitHub or its TLS) wants Sona to install an archive of their choosing, an older or another platform's genuine one, or to show notes or offer a version of their choosing.
- A network that exhausts GitHub's anonymous API allowance (60 calls an hour per IP) wants the check to fail.

**Controls.**

| Control | Rule |
| --- | --- |
| Signed statement binds the version | A manifest carries an Ed25519 signature of `sona-update-v1 NUL target NUL version NUL channel NUL hex(sha256)` (target `darwin-arm64` or `windows-amd64`; channel `prerelease` for a pre-release version, else `stable`; no field can hold a NUL) and the archive's digest is signed again as MyGo's updater checks it. `Feed.Manifest` verifies the statement (`VerifyStatement`) before use: another version, platform or digest than was signed together, or none, is `ErrSignature` (`update_signature`). `Source.Open` checks it again, refuses a version not newer than the running one (`ErrNotNewer`; a build with no release version never updates), and requires the bytes' SHA-256 to equal the statement's before the digest signature. Installs that predate the statement keep working |
| Signed release info | `release.json` (read by the Linux check, the release notes and What's New) carries an Ed25519 signature by the same key of `sona-release-v1 NUL version NUL channel NUL published NUL hex(sha256(notes))` (`update.ReleaseStatement`). A version, time or notes not signed together, a missing signature or another key is `ErrSignature`, never read as a release and never retried through the API. The two prefixes differ, so one signature is no signature of the other |
| Stable feed never carries a pre-release | `releases/latest/download/…` is refused when its manifest or `release.json` names a pre-release version; a release read by tag (the newest tag with Test versions, or What's New's) must name that tag's version |
| The Atom tag is a hint, not a trust anchor | `releases.atom` is parsed with `encoding/xml` (no entity expansion), capped at 4 MiB (longer is refused, not cut). Only an entry linking `{web}/{repo}/releases/tag/{tag}` of this repository with a semantic-version tag without `/`, `?` or `#` counts; a forged feed can at most pick another existing tag whose signed files must name it. Its HTML content is never read |
| Sizes and transport | Manifest 1 MiB, `release.json` 1 MiB, Atom 4 MiB, API answer 1 MiB, enforced by `get` (a longer answer is refused). Archive URLs must be HTTPS (loopback HTTP in tests); size, digest and signature are checked before MyGo sees the archive; a request carries only the fixed User-Agent and an `Accept` |
| The API is the fallback | Only for a release without `release.json` (404), and for a build with no update key (which can't verify). Its answer was never signed: it is as trusted as TLS to `api.github.com` |
| GitHub's limit | A `403` or `429` with `x-ratelimit-remaining: 0` or a `Retry-After` is `*update.RateLimitError`; the service makes no call to GitHub until the reset (clamped between a minute and an hour, so a forged or skewed header can neither make Sona hammer GitHub nor hold checks long) and says "GitHub's limit for this network was reached; Sona will check again after {time}". Nothing else is read as the limit |

**Tests.**

- `internal/update`: `TestReplayedOlderManifestIsNotInstalled`, `TestCrossPlatformManifestIsRefused`, `TestTamperedManifestIsRefused`, `TestSourceHoldsTheDownloadToTheStatementsDigest`, `TestStatementFormat`, `TestReleaseInfoIsRefusedUnlessSignedForThatRelease`, `TestAReleaseWithoutReleaseInfoFallsBackToTheAPI`, `TestGitHubsLimitIsATypedError`, `TestNewestTagFromTheAtomFeed`.
- `cmd/releasesign`: `TestReleasesignWritesVerifiableManifest`, `TestReleasesignWritesVerifiableReleaseInfo`. `internal/services`: `TestSelfUpdateRefusesAVersionTheKeyDidNotSign`, `TestUpdateRateLimitIsSaidAndHoldsEveryCall`, `TestUpdateLimitHoldIsBounded`.

**Residual risks.**

- A replayed older genuine `release.json` or manifest passes its signature, so it can hide a newer release or show older notes until the real file is restored (the statements carry no counter, and a time that is not compared).
- `release.json` signs the notes: a release whose body was edited after publishing keeps the signed notes until re-signed.
- A release signed before the statement existed has none and is refused by builds that check it: run `releasesign` again over its archives. Releases up to `v0.8.0-rc.4` have no `release.json`, so a network that has used its allowance is still refused for those.
- The Atom feed lists only the ten newest releases by publication date: a release with the highest version that ten others were published after is not named there, so Test versions would not offer it until it is one of the ten newest.
- Whoever holds `SONA_UPDATE_KEY` can sign anything; its protection is `docs/maintainers/ci-and-secrets.md`.

### Release builds and CI

The controls live in [maintainers/ci-and-secrets.md](maintainers/ci-and-secrets.md). The rules that came out of past findings:

- Every tool the release build runs is fixed to a version and checked against a hash kept in the repository before it runs; the Go toolchain archive is checked against its published SHA-256; a release, nightly or prerelease run restores and saves no Go cache.
- `makensis` runs on the package folder before the update archive exists, and the folder must hash the same afterwards.
- A tag is never trusted by name: main, the nightly and the release use the CI image only after `build/ci/find-image.sh` verifies `images.yml`'s build provenance on `refs/heads/main`, by digest. Base images in the Containerfiles and the Flatpak workflow are named by digest. A pull request's image build writes `pr-<tag>`, never `<tag>`.
- The release bot's App key is held by octo-sts, not by GitHub; jobs exchange their OIDC token for an installation token under a trust policy in `.github/chainguard/`. The "release tags" ruleset restricts creating, updating and deleting `v*` tags to repository admins and the bot.

## Findings

Weaknesses found in Sona's own code, with the control that closed each one. Where a fix is a component's control, the last column names the section.

| Finding | Risk | Status | Where fixed |
| --- | --- | --- | --- |
| Settings import could set the CDM path (a differently spelled key reached a local field) | Medium | Fixed | "Local inputs"; `internal/config/transfer.go` |
| The CDM child sandbox blocked only inet sockets (environment, bus sockets and home reachable) | Medium | Fixed; residual risks listed | "Linux sandbox" |
| The sandbox failed open (the CDM loaded without seccomp) | Low | Fixed | "Linux sandbox", "Windows sandbox", `Sandbox.loadsCDM` |
| Discord IPC trusted any user's socket or pipe | Low | Fixed | "Discord IPC sockets" |
| NaN or infinite MPRIS volume | Low | Fixed | "Local inputs" |
| Motion artwork followed redirects anywhere | Low | Fixed | "Untrusted media parsers and limits" |
| Another local user could complete the loopback sign-in | Low | Fixed; residual risks listed | "Loopback sign-in" |
| A compromised child could exhaust the parent's memory | Low | Fixed | "CDM host pipe limits" |
| Artwork decoding accepted any registered image format, TIFF included | Low | Fixed | "Untrusted media parsers and limits" |
| Development builds logged the build credentials; the bundle carried them | Low | Fixed | "Diagnostics bundle" |
| The child could reach the user's terminals (`/dev/tty`, `/dev/pts`, `TIOCSTI`) | Medium | Fixed | "Linux sandbox", "macOS sandbox", "Windows sandbox" |
| On Ubuntu the CDM host child could reach the session bus | Medium | Fixed for the `.deb` and `.rpm`; the AppImage keeps a residual risk | "Linux sandbox" (AppArmor profile, `Sandbox.ReachesSockets`) |
| Release builds ran third-party tools without a pin or checksum, next to the artefacts they could change, with a persistent Go cache | Medium | Fixed | "Release builds and CI" |
| CI and release images were trusted by a tag any branch could overwrite | Medium | Fixed; residual risks in `ci-and-secrets.md` | "Release builds and CI" |
| The release bot's App key was readable by branch runs | Medium | Fixed; the exposed key rotated, the key now held by octo-sts | "Release builds and CI" |
| A NUL byte or invalid UTF-8 in on-air metadata broke MPRIS | Low | Fixed | "TuneIn metadata" |
| The `sona` command printed other people's text to the terminal unfiltered | Low | Fixed | "Local inputs" |
| The diagnostics bundle carried the person's city and device names | Low | Fixed | "Diagnostics bundle" |
| The motion-artwork remuxer panicked on a huge `tfhd` base offset | Low | Fixed | "Untrusted media parsers and limits" |
| The fMP4 parser panicked on crafted init segments and fragments | Low | Fixed | "Untrusted media parsers and limits" |
| Server-declared counts and lengths allocated without limit | Low | Fixed | "Untrusted media parsers and limits" |
| Artwork from the CDN was decoded without a pixel limit | Low | Fixed | "Untrusted media parsers and limits" |
| Local broadcaster streams followed any URL (loopback, LAN, cloud metadata) | Low | Fixed | "Local broadcaster streams" |
| CDM message events started unbounded renewal goroutines | Low | Fixed | "CDM host pipe limits" |
| The Last.fm approval token was in the browser's command line | Low | Fixed; residual risks listed | "Sona's own add-ons" |
| The update manifest's version and platform were not signed (downgrade, cross-platform archive) | Low | Fixed; residual risks listed | "Updates" |
| The loopback sign-in could be completed with another account's token (login CSRF) | Low | Fixed | "Loopback sign-in" |
| On macOS any program could read Sona's keychain items without a prompt | Medium | Fixed; residual risks listed | "Credential storage" |
| Update checks used GitHub's rate-limited API and failed with a generic error; the Linux check and the notes read an unsigned answer | Low | Fixed; residual risks listed | "Updates" |
| The diagnostics bundle carried what the person played, looked at and searched for | Low | Fixed; residual risks listed | "Diagnostics bundle" |
| The motion-artwork remuxer built a file many times the size of its input (overlapping frames) | Low | Fixed | "Untrusted media parsers and limits" |

## Areas reviewed without findings

- native Apple ID input handling
- the artwork and motion artwork caches' file and path handling
- parent→child cdmhost framing
- single-instance `Activate` and launch URLs
- the other MPRIS methods
- notifications
- the portal file chooser
- the settings file
- secret stores
- the scrobble queue
- autostart, and the update check's request (its signed files are in "Updates")

## Run the tests

```sh
go test -race ./internal/playback/cdm/... ./internal/playback/cdmhost/... ./internal/playback/fmp4/... ./internal/playback/hls/... ./internal/artwork/... ./internal/config/... ./internal/discord/... ./internal/motion/... ./internal/mpris/... ./internal/playback/ ./internal/playback/coordinator/... ./internal/logging/ ./internal/diag/ ./internal/auth/... ./internal/i18n/... ./internal/lyrics/... ./internal/addons/...
```
