# Authentication

How Sona gets, stores and validates the credentials behind every Apple Music request. Code: `internal/auth` (`Manager`), `internal/auth/devtoken`, `internal/auth/appleid`, `internal/auth/mut`, `internal/auth/store`, `cmd/authspike`. Code cites sections by heading (`docs/auth.md, "Native sign-in"`).

**Decisions**

- The developer token is the web player's own; there is no token server.
- The native form is the primary sign-in. The system browser (loopback) and token paste are fallbacks.
- Sona has no embedded web view.
- A sign-in never falls back silently to unencrypted storage.

## 1. What must be obtained

| Credential | Format | Lifetime | Who needs it |
| --- | --- | --- | --- |
| Developer token | ES256 JWT | at most 6 months by claim; the web player's is about 70 days | every Apple Music API call |
| Music User Token (MUT) | opaque string | months; revocable by Apple or the user | every `/v1/me/*` call and playback |
| Storefront | 2-letter code | stable per account | catalogue paths `/v1/catalog/{sf}/...` |

Personalised calls send `Authorization: Bearer <devToken>` and `Media-User-Token: <mut>`.

## 2. Design rules

- Sona's UI is native (`internal/ui`) and all Apple traffic is Go's, so there is no popup, no `window.opener`, no header rewriting and no web-view storage.
- Every Apple request, playback included, goes through `applemusic.Client`, which sets `Origin` and `Referer` itself ("Credentials and playback").

## 3. Developer token: the web player token

The token Apple's own web player ships. It costs nothing and needs no server, but it is not a documented API and can break when Apple changes the bundle. The fallbacks that fit the same interface are a self-signed `.p8` token or a token endpoint Sona operates.

Code: `internal/auth/devtoken/webplayer.go` (`WebPlayer.Token`, `Invalidate`, `ParseClaims`).

| Aspect | Rule |
| --- | --- |
| Source | `https://music.apple.com/us/browse` references one bundle `/assets/index~<hash>.js`; it holds the JWT in a minified variable passed as `developerToken:` |
| Extraction | Fetch the HTML, take `/assets/index~*.js`, match `"(eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+)"`, accept only claims with `iss == "AMPWebPlay"` |
| Claims | `{"iss":"AMPWebPlay","iat":…,"exp":…,"root_https_origin":["apple.com"]}`, header `kid: WebPlayKid` |
| Origin | `api.music.apple.com` and `amp-api.music.apple.com` answer `/v1/catalog/{sf}/search` with 401 without `Origin`, 200 with `Origin: https://music.apple.com` and `Referer: https://music.apple.com/`. `internal/applemusic` always sets both |
| Refresh | Cached in memory; refetched when fewer than 7 days remain or after a 401 (`Client.Get` invalidates and retries once) |

### 3.1 MUT compatibility

A MUT is accepted by `/v1/me/storefront` together with the web player token. A MUT minted by Sona's own flow is requested with this same token.

## 4. MUT acquisition: sign-in flows

Two flows get a MUT, and both replay Apple's own code paths: the loopback flow ("How the loopback flow works" to "Failure modes handled") and the native flow ("Native sign-in").

### 4.1 How the loopback flow works

Apple's authorize page (`authorize.music.apple.com`) has an official redirect path for pages with no opener:

- The query handler keeps the base64 third-party info (`a`) and the `referrer` param. The stored `ReferrerUrl` is `document.referrer`, **replaced by the `referrer` param when both share an origin**.
- After sign-in it runs `window.location.assign(`${ReferrerUrl}#${btoa(JSON.stringify({cid, itre, musicUserToken}))}`)`. The fragment matches `^#([a-zA-Z0-9+/]{200,}={0,2})$`, the format MusicKit JS reads.
- The start URL is `https://authorize.music.apple.com/woa?a=<btoa(thirdPartyInfo)>&referrer=<callback URL>&app=music&p=subscribe`, with `thirdPartyInfo = {thirdPartyIconURL, thirdPartyName, thirdPartyParameters, thirdPartyToken: <devToken>}`.
- Apple redirects back to the **whole** `referrer` href (path included), so the callback URL can carry a per-attempt path ("Loopback server security").

### 4.2 Sequence

```mermaid
sequenceDiagram
  participant UI as Native UI
  participant Go as Go AuthService
  participant LB as Loopback server (127.0.0.1:random)
  participant B as System browser
  participant AZ as authorize.music.apple.com
  participant ID as idmsa.apple.com
  participant API as api.music.apple.com

  UI->>Go: SignIn()
  Go->>Go: devToken = webplayer.Token()
  Go->>LB: start, nonce N (128-bit), state S (256-bit), 10 min deadline
  Go->>B: open http://127.0.0.1:P/auth/N/start?t=T (single-use ticket T)
  B->>LB: GET /auth/N/start?t=T
  LB-->>B: Set-Cookie sona_signin=K (HttpOnly, SameSite=Strict, Path=/auth/N/); page: Referrer-Policy unsafe-url, location.replace(authorizeURL)
  B->>AZ: GET /woa?a=b64(info)&referrer=http://127.0.0.1:P/auth/N/callback/S&app=music&p=subscribe
  AZ->>ID: Apple ID sign-in (+2FA)
  ID-->>AZ: validateMusicKitToken
  AZ-->>B: location.assign(callback + "#" + b64({cid,itre,musicUserToken}))
  B->>LB: GET /auth/N/callback/S (cross-site navigation: no cookie; fragment stays client-side)
  LB-->>B: page JS reads location.hash, history.replaceState to /auth/N/callback (S leaves the address bar), POST /auth/N/complete
  B->>LB: POST /auth/N/complete {fragment, state: S} + cookie K (same-origin fetch)
  LB->>Go: decode, single-use consume N
  Go->>API: GET /v1/me/storefront (Bearer + Media-User-Token)
  API-->>Go: 200 {data:[{id:"<storefront>"}]}
  Go->>Go: store MUT (keyring), storefront (DB)
  Go-->>UI: event auth:changed {state: signed_in}
  LB-->>B: "You can close this window"
```

### 4.3 Surfaces

| Surface | Role | Notes |
| --- | --- | --- |
| Native form | Primary | Sona's own account, password and code form; Go speaks Apple's sign-in protocol ("Native sign-in") |
| System browser | Fallback | `AuthService` opens the start URL through `Deps.OpenURL` (`mygo.Shell.OpenExternal`: XDG portal or `xdg-open`, `open`, the Windows shell). The user's own password manager, passkeys and Apple session apply. For accounts the native form cannot serve (security keys only, account repair prompts) |
| Manual token paste | Escape hatch | The user copies the `media-user-token` cookie from `music.apple.com`; `SignInWithToken` validates it with `/v1/me/storefront` before storing |
| Embedded web view | Not offered | Sona has no web view |

**Passkeys on macOS.** The sign-in screen says "passkey (Touch ID or your Mac's password)": the browser offers the account's iCloud Keychain passkey on Apple's page. Sona cannot request the passkey itself: an `apple.com` passkey needs a `webcredentials` associated domain only Apple can grant, and `ASWebAuthenticationSession` gives no passkey capability over opening the browser.

### 4.4 Referrer robustness

- WebKit/Safari ITP and some privacy modes trim cross-site referrers to the origin. The flow still works: the `referrer` param is honoured whenever its origin equals `document.referrer`'s origin, and the loopback origin is unique per attempt (random port).
- If the referrer is stripped entirely (`no-referrer` policies, extensions), Apple has nowhere to redirect. The signal is a start page hit with no callback before the deadline; the UI then offers the other surface or token paste.
- The start page sets both the `Referrer-Policy: unsafe-url` header and `<meta name="referrer" content="unsafe-url">`.

### 4.5 Loopback server security

Threat model and controls: `docs/security-review.md`, "Loopback sign-in". The rules the code follows:

**Listener and paths**

- Bind `127.0.0.1` only, on a random port. One server per attempt, shut down on completion, cancel, deadline or a replayed start link.
- Paths are prefixed with a 128-bit random nonce, consumed once. Unknown paths are 404.
- A request whose `Host` is not `127.0.0.1:<port>` is refused (DNS rebinding).
- After the attempt ends every start link and `/complete` answer 410.

**Other local users**

- **Socket owner (`ownerOnly`).** On Linux the listener drops every connection whose client socket (looked up in `/proc/net/tcp` and `tcp6`) another uid owns, or that it cannot find. macOS refuses `KERN_PROCARGS2` across users, so the start cookie is the binding there. Windows has no socket owner check.
- **Start links.** Each carries a random ticket and works once (`mut.Session.StartURL`). A ticket loaded twice ends the attempt (`mut.ErrStartReused`). "Open the page again" and "Copy link" get a new link from `AuthService.SignInLink`.

**The cookie**

- Loading a start link sets `sona_signin`: 256 random bits, never in a URL; host-only, `Path=/auth/<nonce>/`, `HttpOnly`, `SameSite=Strict`, `Max-Age` = the rest of the attempt. No `Secure` or `__Host-` (both need https).
- `POST /complete` requires it (constant-time compare, 403 otherwise) and deletes it on success.
- `Strict` suffices: Apple's redirect to `/callback` is cross-site and carries no cookie, but `/callback` receives nothing (the token stays in the fragment). The same-origin `fetch` to `/complete` sends it.

**The callback state** (login-CSRF defence)

- The cookie binds the browser, not the fragment, so each attempt also has a 256-bit `state`, found only in the `referrer` Sona gives Apple: `http://127.0.0.1:<port>/auth/<nonce>/callback/<state>`. It is in no start link and not in the cookie.
- `GET /callback/<state>` serves the page only when the state matches (constant-time). `/callback` alone, or a wrong or extra segment, is 404. The page carries the state, replaces the address with `/auth/<nonce>/callback` (`history.replaceState`) and posts `{fragment, state}`.
- `POST /complete` also requires the state (403 otherwise; the attempt keeps waiting).
- The callback page sets `Referrer-Policy: no-referrer` and loads nothing, so the path goes nowhere else.

**Requests and responses**

- `POST /complete` requires `Origin: http://127.0.0.1:<port>`, the cookie, the state and `Content-Type: application/json`; body at most 16 KiB.
- Every response sets `Cache-Control: no-store` and the CSP `default-src 'none'; script-src 'nonce-…'; connect-src 'self'`.
- Never log the fragment, the MUT, the dev token or the cookie. `slog` uses a redacting `LogValuer` on token types.

### 4.6 Failure modes handled

| Situation | Signal | Sona behaviour |
| --- | --- | --- |
| No Apple Music subscription | authorize routes to `ErrorNoSubscription`; no callback | "Apple Music subscription required"; offer retry |
| Unsupported country | route `error-unsupported-country` | same, with the storefront message |
| User closes the tab | deadline with no callback | back to `signed_out`, toast |
| Restricted account | `itre == "1"` in the fragment | store the flag; hide explicit content |
| Fragment decodes but `/v1/me/storefront` is 401/403 | validation failure | discard the MUT; report; offer retry |
| Second `SignIn` while one is pending | existing attempt | cancel the old attempt (close its server), start a new one |
| Start link loaded twice | `mut.ErrStartReused` | the attempt ends; "the sign-in link was opened twice; start the sign-in again" |
| `POST /complete` without the cookie | 403 | keep waiting for the browser that started it |
| `/complete` without the right state, or `/callback` without it | 403 / 404 | keep waiting. If Apple or the browser drops the path, the page says "This sign-in page is not the one Sona opened" and the attempt times out: offer retry or token paste |

### 4.7 Native sign-in (`internal/auth/appleid`)

Sona collects the Apple Account name, password and two-factor code in its own UI. Go replays the requests Apple's sign-in widget and the authorize page make, so no browser or web view is involved. The password is used for one SRP exchange, never stored, never logged; each attempt has its own cookie jar, discarded when it ends.

#### Apple requests

| Step | Request |
| --- | --- |
| Start | `/woa` → `activate.apple.com/mkauth?jwtToken=<dev>&LogoURL=` → `idmsa.apple.com/IDMSWebAuth/auth?oauth_token=…` (boot args `widgetKey`, `oauth_token`, `appReturnUrl=…/validateMusicKitToken?Pod=..&liteSessionId=..`, `appId` 165; hidden `callBackForm` with `oAuthToken`, `scnt`) |
| Widget frame | `/appleauth/auth/authorize/signin?frame_id&client_id=<widgetKey>&redirect_uri=https://idmsa.apple.com&response_type=code&response_mode=web_message&state&authVersion=latest` (first-party OAuth) issues `scnt`, `X-Apple-ID-Session-Id`, `X-Apple-Auth-Attributes`, `X-Apple-HC-Challenge`/`-Bits` |
| SRP init | `POST /appleauth/auth/signin/init {a, accountName, protocols:["s2k","s2k_fo"]}` → `{iteration, salt, protocol, b, c}` |
| SRP complete | `POST /appleauth/auth/signin/complete?isRememberMeEnabled=false {accountName, rememberMe, m1, c, m2}` + `X-APPLE-HC`; 200 signed in, 409 two-factor |
| Two-factor options | `GET /appleauth` (409 `Location` or `/auth`) with `Accept: text/html`; the first `<script class="boot_args">` gives `direct.hasTrustedDevices` and `direct.twoSV.phoneNumberVerification` (`trustedPhoneNumbers`, `phoneNumber`, `securityCode.length`; `bridgeInitiateData` overrides `twoSV`, `trustedDeviceVerification.phoneNumberVerification` is the fallback) |
| Two-factor codes | `POST …/verify/trusteddevice/securitycode {securityCode:{code}}`; `PUT …/verify/trusteddevice/securitycode` (resend); `PUT …/verify/phone {phoneNumber:{id},mode}`; `POST …/verify/phone/securitycode`; `GET …/2sv/trust` |
| Widget success | `POST https://idmsa.apple.com/auth` (`callBackForm`) → `validateMusicKitToken` → 302 to `authorize.music.apple.com/?liteSessionId&pod&appleId&…` |
| Token | `GET https://p<pod>-buy.itunes.apple.com/commerce/account/getMusicUserToken?liteSessionId&jwtToken=<dev>` → `{musicUserToken, itre}` (the consent page's Approve button, no cookies) |

Protocol details:

- **SRP-6a**: RFC 5054 2048-bit group, SHA-256, `k=H(N‖PAD(g))`, `x=H(s‖H(":"‖P))` (empty identity), `P=PBKDF2-SHA256(SHA256(pw) or hex(SHA256(pw)) for s2k_fo, s, i, 32)`, `u=H(PAD(A)‖PAD(B))`, `K=H(PAD(S))`, `M1=H(H(N)⊕H(PAD(g)) ‖ H(lower(account)) ‖ s ‖ A ‖ B ‖ K)`, `M2=H(A‖M1‖K)`.
- **Hashcash**: `1:<bits>:<UTC yyyymmddhhmmss>:<challenge>::<n>`, SHA-1 with at least `bits` leading zero bits.
- **Headers** on every `/appleauth` request: `X-Apple-Widget-Key`, `X-Apple-OAuth-{Client-Id,Client-Type=firstPartyAuth,Redirect-URI,Response-Mode,Response-Type,State}`, `X-Apple-Frame-Id`, `X-Apple-App-Id`, `X-Apple-Locale`, `X-Apple-Alt-TokenCookie-Flg`, `X-Apple-Requestor-OAuthToken`, and the rolling `scnt` / `X-Apple-ID-Session-Id` / `X-Apple-Auth-Attributes` of the previous response. Sona does not send the browser fingerprint `X-Apple-I-FD-Client-Info`.

#### Tests

- `internal/auth/appleid/testdata/srp_vectors.json` comes from Apple's own SRP worker run under Node with a fixed private value; the Go client reproduces A, M1 and M2 byte for byte for `s2k` and `s2k_fo`.
- `appleidtest` is a fake server that checks SRP with a real server-side computation, the hashcash stamp and header rotation; the `auth` and `appleid` tests run the whole flow against it.

#### Manager API

In `internal/auth/native.go`. `SignInWithPassword(account, password)` returns `nil` (signed in) or the `*appleid.SecondFactor`. `SubmitSecurityCode(code, phoneID, mode)` (phoneID 0 = trusted device), `SendCodeToPhone(phoneID, mode)` and `ResendSecurityCode()` act on the pending attempt. While waiting the state is `signing_in` with `Status.SecondFactor` set.

#### Two-factor routing

Apple prompts the trusted devices when the password is accepted; the widget only reads the options. Read them from the HTML boot data, not `GET /appleauth/auth` as JSON (its `trustedDeviceCount`/`noTrustedDevices` miss the devices).

Sona offers every route the account has. The code step shows a three-way switcher, **Apple device**, **Text message**, **Phone call**:

- Apple device is disabled ("No Apple device is signed in to this account…") when `hasTrustedDevices` is false.
- Text and call are disabled when the account lists no phone.
- Text or call with one number asks Apple at once; with several, the number picker opens with that method preselected.
- Apple device again returns to the device code with no request.

| Boot data | `SecondFactor` | Opens on |
| --- | --- | --- |
| `hasTrustedDevices` | `TrustedDevices`, `Phones` from `trustedPhoneNumbers`, `SentToPhone` 0 | device code; text and call one click away |
| no devices, `phoneNumberVerification.phoneNumber` set | `SentToPhone` = that phone (Apple already texted it) | code entry for that number |
| no devices, `trustedPhoneNumbers` only | `Phones`, `SentToPhone` 0 | number picker (choosing a single number sends one more code, which is harmless) |
| no phones and no devices, or security keys only | `ErrUnsupported2FA` | browser sign-in |

`appleid.Session` checks the route before any request: device codes and `ResendDeviceCode` need trusted devices; `SendCodeToPhone` and phone codes need a listed phone and mode `sms` or `voice`. Anything else returns `ErrOutOfOrder` and the attempt stays open. When `phoneNumberVerification.enableNonFTEU` is set, a texted code is submitted with `phoneNumber.nonFTEU: true`. Apple's SMS-consent interstitial and `smsSpeedbumpEnabled` speed bump are not reproduced.

#### Native failure modes

`internal/ui/account/signin.go` (`errorCopy`) words each case.

| Situation | Signal | Sona behaviour |
| --- | --- | --- |
| Wrong password or unknown account | `signin/complete` 401 `-20101` | attempt ends, prior state returns, Apple's message in `LastError` |
| Wrong code | 400 `-21669` | attempt stays open, "Incorrect verification code." |
| Too many codes or send failure | Apple service error | attempt stays open, Apple's message in `LastError` |
| Locked account | 403 or `-20209`/`-20283`/`-24761` | attempt ends; offer browser sign-in |
| Account repair or terms | `412`, `ErrActionRequired` | attempt ends; point to account.apple.com or browser sign-in |
| Security keys only (`twoSV.fsaVerification`) or no 2FA route | `ErrUnsupported2FA` | attempt ends; offer browser sign-in |
| No subscription or unsupported country | authorize redirect `isAppleMusicSubscriber=false`, `ERROR_NO_DSID`, `/error/no-subscription`, `supported=0` | attempt ends with the matching message |
| No code before `SignInTimeout` | deadline | `signed_out` (or prior state), "sign-in timed out" |
| `CancelSignIn`, `SignOut`, or a new attempt | none | pending session dropped; later code submissions return `ErrOutOfOrder` |

## 5. Lifecycle and state machine

`auth.Manager` (`internal/auth/manager.go`) publishes every transition through `Manager.OnChange` (the `auth:changed` payload is `auth.Status`).

```mermaid
stateDiagram-v2
  [*] --> restoring
  restoring --> signed_out: no MUT in store
  restoring --> signed_in: MUT + cached account (validate in background)
  restoring --> validating: MUT, no cached account
  restoring --> signed_out: keyring failed or silent for 30 s (Keyring unavailable)
  signed_out --> signed_in: the silent keyring answers late (MUT + cached account)
  signed_out --> restoring: RetryKeyring()
  validating --> signed_in: /v1/me/storefront 200
  signed_in --> needs_reauth: MUT rejected (once)
  validating --> needs_reauth: MUT rejected
  signed_in --> error: developer token rejected
  signed_out --> signing_in: SignIn() / SignInWithPassword()
  signing_in --> validating: callback received / native MUT minted
  signing_in --> signing_in: SecondFactor pending (wrong code, resend, SMS)
  signed_out --> validating: SignInWithToken()
  validating --> signed_in: stored
  signing_in --> signed_out: cancel / deadline / error (back to prior state)
  needs_reauth --> signing_in: SignIn() / SignInWithPassword()
  signed_in --> signed_out: SignOut()
```

### Start and the keyring

`Start` is off the first-paint path: it returns at once and reads the store in the background (`main` calls it after the services have subscribed).

| Time | `Status.State` | `Status.Keyring` | What the UI shows |
| --- | --- | --- | --- |
| until the store answers | `restoring` | empty | skeletons, not a sign-in prompt |
| past 1 s (`Config.KeyringSlow`) | `restoring` | `waiting` | "waiting for the keyring" (status banner, account dialog) |
| past 30 s (`Config.KeyringTimeout`), or the store fails | `signed_out` | `unavailable` | "Try again" (`RetryKeyring`) |

- An unlock prompt or a Secret Service that never answers holds nothing but sign-in.
- `RetryKeyring` opens the store afresh, so it probes the keyring again.
- An answer that comes later applies as if it had come in time, unless a sign-in, sign-out or retry came first.
- A keyring that never answers is never taken as unavailable for the file fallback ("Storage").

### Offline and failed attempts

- Offline-first: `Start` reads only the store and the cached account, so a cold start never waits for the network.
- Network and 5xx errors during validation keep the MUT, set `Status.Offline` and retry with exponential backoff (2 s to 5 min). Offline never means `needs_reauth`.
- A failed sign-in returns to the state before it. A second `SignIn` (or `SignInWithToken`) cancels the pending attempt and closes its loopback server.
- The UI renders from SQLite in `restoring`/`validating` and while `Status.Offline` is set.

### 401/403 triage

Apple returns 401 for a bad dev token and 401/403 for a bad MUT, so the status alone cannot tell them apart (a bogus MUT on `/v1/me/storefront` is `403 {"code":"40300","detail":"Invalid authentication"}`).

1. On 401 from any endpoint: `WebPlayer.Invalidate()`, refetch the dev token, retry once (`applemusic.Client.Do`).
2. A 401/403 that survived the retry goes to `Manager.ReportUnauthorized`. The manager re-checks `/v1/me/storefront`; if that still fails it probes `/v1/storefronts/{sf}` without the MUT.
3. Catalogue OK means the MUT is bad (`needs_reauth`). Catalogue 401/403 means the developer token is rejected (`error`, "developer token rejected"). Network errors change nothing.

Never loop:

- Each request retries at most once.
- One probe runs at a time, with a cooldown (`Config.TriageCooldown`, 1 minute).
- `needs_reauth` is entered once; later reports are ignored until a new sign-in.
- In `needs_reauth`, `UserToken()` returns "" so catalogue requests keep working.

## 6. Credentials and playback

- Playback runs in Sona's own engine (`internal/playback/native`, `docs/architecture.md`, "Playback and DRM"). Credentials never leave the Go parent process.
- Every playback request (`webPlayback`, `widevineCert`, `acquireWebPlaybackLicense`, radio `play/assets` and licence, play-activity reports) goes through `applemusic.Client`, which adds the developer token, `Media-User-Token` and `Origin: https://music.apple.com` per request, reading the MUT from `Manager.UserToken()`.
- The CDM host child receives only certificates, licence responses and encrypted media over its pipe. It never sees a token and makes no network requests.
- A 401/403 from a playback request is `applemusic.ErrUnauthorized`: the engine emits `auth`, the coordinator pauses with `AuthRequired`, and the services layer passes the error to `Manager.ReportUnauthorized` ("Lifecycle and state machine" triage).
- Sign-out stops playback, clears the queue and wipes user data (`db.WipeUserData`). Undelivered play-activity events are stored without credentials (tokens are added at send time).

## 7. Storage

### The MUT store

- `internal/auth/store`: `store.SystemKeyring`, service `sona`, key `mut`, value JSON `{token, obtained_at, restricted}`. `store.Open` probes the keyring by reading the real entry.
- The dev token is not stored (refetched from the web player). SQLite holds metadata only (`auth.AccountStore`): storefront id and name, language, `itre`, obtained and validated timestamps.

| OS | Keyring (`store.SystemBackend`) | Library |
| --- | --- | --- |
| Linux | freedesktop Secret Service (`secret-service`) | `github.com/zalando/go-keyring` |
| macOS | login Keychain (`keychain`) | Sona calls Security.framework itself, so only Sona's executable reads its items without a prompt (`docs/security-review.md`, "Credential storage"). An item go-keyring made through `/usr/bin/security` is moved on first read |
| Windows | Credential Manager (`credential-manager`) | `github.com/zalando/go-keyring` |

macOS signs Sona ad hoc, so after an update it asks once before Sona reads its items. Always Allow ends it; Deny falls back to the file below.

### Keyring access (`internal/auth/vault.go`)

The manager uses the store only off the caller's path:

- `Config.Open` (normally `store.Open`) and every `Get`/`Set`/`Delete` run one at a time, in order, each on its own goroutine.
- Callers wait at most `Config.KeyringTimeout` (30 s). A call the caller stopped waiting for still runs, and later ones queue behind it, so writes reach the keyring in order however late it answers.
- A sign-in whose write times out, or is cancelled while it waits, fails with `ErrKeyringTimeout` (error code `keyring`) and queues a write that puts back the token the manager still has, so a late write cannot leave the abandoned sign-in stored.
- A sign-out whose delete times out reports it; the delete runs once the keyring answers.
- The keyring calls have no deadline of their own: an activatable Secret Service that never starts costs two D-Bus activation timeouts (about 4 minutes), and an unlock prompt waits forever if nobody answers it.

### Fallback file

- When the keyring is unavailable (Linux: no gnome-keyring/kwallet, or an unlock prompt dismissed), `Open` falls back to `credentials.json` (`store.FileName`) in Sona's config directory: mode 0600, written atomically, owned by the user.
- `Store.Backend()` reports `file (unencrypted)`. Settings and Diagnostics show a "credentials stored unencrypted" warning, `Open` logs one, and the account menu and dialog say so before a sign-in, with "Try again" to probe the keyring again.
- Never fall back silently, and never because the keyring is slow: only an error from the keyring selects the file.
- Once the keyring is reachable again, the file is moved into it and deleted.

### Other secrets

They use the same store through `store.OpenSecretWith(configDir, key, keyring, logger)`: one keyring entry per key under service `sona`, the same probe, and a 0600 fallback file `credentials-<key>` that moves into the keyring once it is reachable. Settings → Connections shows the "stored unencrypted" warning for the scrobblers' secrets.

| Key | Secret |
| --- | --- |
| `lastfm` | the Last.fm session key |
| `listenbrainz` | the ListenBrainz user token |
| `musixmatch` | Musixmatch's anonymous user token, for lyrics; replaced by itself when Musixmatch stops accepting it |

Apple sign-out does not disconnect the scrobblers: they are separate accounts. Disconnecting one in Settings → Connections deletes its keyring entry, its fallback file and its unsent listens.

### Sign-out

`SignOut()` runs, in order:

1. Clear the in-memory token.
2. Delete the keyring entry and the fallback file.
3. Delete the account metadata.
4. Run the `OnSignOut` hooks in registration order (engine sign-out, engine storage, optional user data).

Every step runs even if one fails; failures are returned and shown in `Status.LastError`. The library cache stays unless the user also chooses "clear library".

## 8. Maintainer check: the callback path

The callback state relies on Apple returning to the full `referrer` path. Unit tests cannot show that and it needs a real Apple Account. If Apple dropped the path, the sign-in would fail closed (404 page, timeout), never open. Run it after a change to `internal/auth/mut` or when sign-in breaks, in a private browser window:

1. `devenv shell -- go run ./cmd/authspike -open=false` prints a start link and waits. (`-native` runs the native sign-in; `-save .env` writes the MUT for local testing.)
2. Open the link in the private window and sign in (password and code, or passkey).
3. After Apple's last page the address bar shows `http://127.0.0.1:<port>/auth/<nonce>/callback/<43 characters>` for a moment, then `…/callback` without the state, and the page says "Signed in. You can close this window and return to Sona." `authspike` prints `signed in: storefront=<id> (<name>)`.
4. Failure: the page says "This sign-in page is not the one Sona opened" (the address bar shows `…/callback#…` with nothing after it) or `authspike` times out. Note the browser and what the address bar shows. Repeat in Safari ("Referrer robustness"'s referrer trimming applies) and in Firefox or Chrome.
