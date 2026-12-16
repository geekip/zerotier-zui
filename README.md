# ZUI · Self-host your ZeroTier Planet

**English** | [简体中文](README.zh-CN.md)

ZUI is a web console for running your own ZeroTier root servers and managing a self-hosted network controller on Linux. A custom Planet tells ZeroTier One which roots to contact. Use ZUI to generate the signed `planet` file for your roots and share it with your devices.

From the same console you can create networks, authorize devices, and see how they connect. The `zerotier-zui` executable includes the web interface. ZeroTier One runs independently and continues serving your networks when you stop ZUI.

## Features

- **Private root servers.** Define a Planet with one to four roots. Each entry pairs a root’s ZeroTier public identity with the IP address and port your devices can reach.
- **Networks and members.** Search networks by name or ID, share join links, and see directly connected IPv4 subnets and online member counts. Authorize private-network members, assign IPs, and inspect direct or relayed connections, latency, and client versions when available.
- **Network configuration.** Manage routes, IPv4 and IPv6 address pools, DNS servers, MTU, multicast, and broadcast settings.
- **Flow rules.** Edit ZeroTier rules in CodeMirror. Validate a draft to highlight the line with an error, then save to apply it to the network.
- **Service control.** Start, stop, or restart the local ZeroTier One service from the console.
- **Access and appearance.** Sign in with a password and optional authenticator-based two-factor authentication (2FA). The interface supports English and Simplified Chinese. Language and theme preferences are saved in each browser.

## Web interface

**Network overview** · Network IDs, IPv4 subnets, and online member counts.

![Network list in the light theme showing network names, IDs, CIDRs, and online counts](screenshot/home.png)

**Dark theme** · The same network list in dark mode.

![Network overview with the dark theme enabled](screenshot/darken.png)

**Node management** · Review authorization, assigned addresses, and connection status.

![Network members with authorization switches, IP addresses, and connection status](screenshot/node.png)

**Network configuration** · Edit network settings and managed routes.

![Network configuration with section navigation and the managed routes table](screenshot/config.png)

**Flow rules** · Edit and validate the policy for one network.

![Flow rules editor with the network policy and validation controls](screenshot/rules.png)

## Quick start

1. On a Linux amd64 host, install ZeroTier One with controller support. Run ZUI under an account that can access the daemon's working directory and read its `authtoken.secret` file.
2. Place the Linux amd64 `zerotier-zui` binary on the host. To build it yourself, see [Development](#development). Start ZUI from that directory.

   ```sh
   chmod +x ./zerotier-zui
   ./zerotier-zui -data ./zui-data
   ```

3. Open <http://127.0.0.1:8080> on that host. On first start, ZUI generates a password and stores it in `./zui-data/config.json` under `security.password`. Use that value to sign in. You can change it and enable 2FA in **Settings → Security**.
4. If ZeroTier One is stopped, start it from **Settings → ZeroTier**. On the home page, choose **Create network**. For a private network, have the device join using the network ID or shared link, then authorize it in **Node management**.

Run `./zerotier-zui -v` to print the version and `./zerotier-zui -h` to see all startup options. The running server also reports its version in **Settings → ZUI**.

### Set up private root servers

1. In **Settings → Planet**, select **Manage**. For each root server, enter the contents of its `identity.public` file and a reachable endpoint in `IP/port` format, such as `203.0.113.10/9993`.
2. Select **Generate and restart**. ZUI signs the Planet, replaces the `planet` file in the local ZeroTier One working directory, and restarts the local service.
3. Select **Copy link** to share the signed file. On each additional root and each client that will use this Planet, download the file as `planet`, place it in the ZeroTier One working directory, and restart ZeroTier One there.

## FAQ

**How does ZUI find ZeroTier One?**

| Item | Search order |
| --- | --- |
| Executable | `./zerotier-one` → `/usr/bin/zerotier-one` → `/usr/sbin/zerotier-one` |
| Working directory | `./one-data` → `/var/lib/zerotier-one` |

Here `./` means the directory containing the **ZUI executable**. A portable `one-data` directory must contain a valid private node identity or a valid first-start configuration such as `local.conf` or `planet`. You can override either path in **Settings → ZeroTier**. Relative overrides also resolve from the executable. To restore discovery, remove the corresponding `zerotier.path` or `zerotier.home` field from `config.json` while ZUI is stopped, then restart it.

**How do I access ZUI from another machine or use HTTPS?**

ZUI listens on loopback by default. To allow LAN access, start it with `./zerotier-zui -data ./zui-data -bind 0.0.0.0`. Explicit `-bind` and `-port` values are saved for future starts. For HTTPS, keep ZUI on loopback and add this location to an Nginx server that already has a TLS certificate.

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

**When does a port change take effect?**

A Web port saved in **Settings → ZUI** takes effect the next time ZUI starts. A ZeroTier port saved in **Settings → ZeroTier** goes into the daemon's `local.conf` and takes effect when ZeroTier One restarts.

**How do I recover access if I lose my authenticator?**

Stop ZUI, clear the 2FA binding using the same data directory, then start ZUI and sign in with your existing password.

```sh
./zerotier-zui -data ./zui-data -reset-2fa
./zerotier-zui -data ./zui-data
```

**Which Planet URL should I share with remote devices?**

Open ZUI at an address those devices can reach. In **Settings → Planet**, **Copy link** gives you the public `/planet` URL on that same host and port. Clients can download it without signing in. Keep `planet-signing.key` in the ZUI data directory so you can sign future updates to the same Planet.

## Developers

### How it works

The Svelte interface uses Bits UI and Lucide and talks to the Go server over a same-origin API. Go embeds the production files from `web/dist` and uses the local ZeroTier APIs to read networks, members, and peer observations and to apply changes. The editor and server validate flow rules with the same ZeroTier rule compiler.

| Location | Contents |
| --- | --- |
| ZeroTier One working directory | Node identity, controller networks and memberships, and the active Planet file. The running daemon provides current peer paths and latency. |
| ZUI data directory · `config.json` | Web listener, session lifetime, ZeroTier path overrides, administrator password, and 2FA settings. The file has mode `0600`. |
| ZUI data directory · `zui.db` | Network descriptions and the editable flow-rule source, keyed by network ID. |

Login sessions live in memory and expire when ZUI restarts. The default lifetime is 12 hours and can be set to 1–480 hours. The browser sends the selected language with API requests so server messages match the interface.

### Development

Building the Linux amd64 executable requires Go 1.26 or later, npm, and Make. Use Node.js 22.12+ or 24 and run these commands from the repository root.

```sh
npm --prefix web ci
make build
./build/linux-amd64/zerotier-zui -data ./zui-data
```

Once the web dependencies are installed, start Vite to work on the interface with sample networks.

```sh
npm --prefix web run dev
```

Open the URL printed by Vite and choose **Try demo** or sign in with `ZUI-demo-2026`. The mock stores changes in the browser and can be used without a local ZeroTier service.

Build once so the embedded assets exist before running the Go tests. The race detector requires a C compiler. Install Chromium for Playwright before the first browser test.

```sh
(cd web && npx playwright install chromium)
go test -race ./...
npm --prefix web run check
npm --prefix web run test:review
```

The optional daemon integration test uses a temporary ZeroTier home and ports. Set `ZUI_TEST_ZEROTIER` to the absolute path of a `zerotier-one` executable with `zerotier-idtool` alongside it.

The source is organized into the [Go entry point](cmd/zerotier-zui), [backend](internal/server), and [web interface](web/src).
