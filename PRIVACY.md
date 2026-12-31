# Privacy policy

[Українською](PRIVACY.uk.md)

Shaurma Launcher is open source: everything below can be checked in the code of this repository.
This page lists what the launcher sends over the network, to whom, and where to turn it off.
The launcher has no ads and no usage statistics; data is not sold.

## Summary

| What | Where to | When | How to turn off |
|---|---|---|---|
| Game files, mods, modpacks | Mojang/Microsoft, Modrinth, CurseForge, mod-loader sites | when installing and starting | — (the game cannot start without them) |
| Update check | `api.shaurma-launcher.org`, GitHub | at start | — |
| Microsoft sign-in | Microsoft, in your browser | when you add an account | do not add a Microsoft account |
| Friends, chat | Shaurma servers | with a Shaurma account | sign out of the Shaurma account or do not create one |
| Cloud play time | Shaurma servers | with a Shaurma account | Settings → "Don't store play time in the cloud" |
| Playing with friends directly (P2P) | Shaurma servers | when you play over P2P; the P2P state, with a Shaurma account | Settings → P2P connection → "Direct P2P connection by IP" |
| Friends' access to your server | your friend, through Shaurma servers | only after you allow it | server page → "Friend access" |
| Shaurma skins in the game | Shaurma servers (skins and profiles only) | while playing | installer option or Settings |
| Cloud copies | your Google Drive | only after you sign in with Google, when you send or update | Settings → Storage → Cloud → Disconnect |
| AI helpers | Groq, Google Gemini | when you press the button | Settings → AI crash analysis; others: do not press |
| Log sharing | mclo.gs | when you press the button | do not press |
| Private modpacks | Shaurma servers | only if you added a certificate | Settings → Access → "Unlink this device" |
| Discord Rich Presence | the Discord app on your computer | while you play | Settings → Discord Rich Presence |

Each item in detail below.

## Always (needed for the launcher to work)

- **Game files and metadata:** Mojang/Microsoft (versions, libraries, assets, skins), mod loaders (Forge, NeoForge,
  Fabric, Quilt, Paper, Purpur and others), Modrinth and CurseForge (searching and downloading mods and modpacks).
- **Updates:** the launcher asks `api.shaurma-launcher.org` which version is current. It sends the update channel (stable
  or beta) and the installed version; the updater also sends the platform (Windows or Linux). If that server does not
  answer, the launcher reads the latest release from this repository on GitHub. Files are downloaded from this repository's
  GitHub Releases and compared with a signed list of files before installation: a file that is missing from the list or
  differs by a single byte is not installed. If an update is rejected, the updater sends a short report: the version and
  the reason. Older builds still download updates from the Shaurma CDN.
- **Microsoft sign-in:** happens on Microsoft's own page in your browser; the launcher never sees your password. The
  resulting sign-in tokens are kept on your computer only.

## Private modpacks (only if you add an access certificate)

Some modpacks are private. To open them, you add a certificate file once. Activation sends the certificate, a device key
created on your computer (its public part only), the launcher version, the operating system and, if you enter it, your
nickname. The server keeps a device record (public key, time, IP address, launcher version) so that access can be granted
and withdrawn. Devices not used for 180 days are removed automatically. The secret part of the device key stays on your
computer (on Windows it is protected by the system).

**How to turn off:** Settings → Access → "Unlink this device" removes the key from your computer and from the server at
once. Without a certificate this section does not appear at all.

## Shaurma account: friends, chat, play time

- **Friends and chat:** your account ID, nickname, friend list and messages go to Shaurma servers, which deliver them to
  your friends and keep the history so it is available on each of your computers. The connection to the server is
  protected (HTTPS), but the message text is stored on the Shaurma server: this keeps the history available on any of
  your devices and accounts in the launcher. Do not send passwords or other secrets in chat.
- **Cloud play time:** turned on together with the Shaurma account, so your total play time is shown on your profile on any
  computer. Only daily totals are sent (seconds and number of sessions for the last 14–80 days; older history once as
  monthly totals) and how many modpacks have play time. Modpack names, mod lists and time per modpack stay on your
  computer. Friends who open your profile see only the total time and the number of modpacks.

**How to turn off:** play time — Settings → "Don't store play time in the cloud", or stop recording time altogether with
"Record time in packs". Friends and chat work only with a Shaurma account; without one, none of this is sent.

## Playing with friends directly (P2P)

Shaurma servers help the two computers find each other and, if a direct connection is not possible, pass the connection
between them. This happens only when you play with a friend over P2P.

With a Shaurma account the launcher also tells Shaurma servers whether P2P works on your computer: the state (works, ready,
off, does not work), a code of the last failure reason and your address inside the P2P network. Only the latest state is
kept. It contains neither the addresses of servers you join nor error texts.

The log of your P2P joins stays on your computer: the "Connection" window at the top of the launcher. You copy and send a
report from it yourself. The same window shows the ping: for that, the launcher sends an empty request to the Shaurma
server every 15 seconds while its window is visible.

**How to turn off:** Settings → P2P connection → "Direct P2P connection by IP". For the firewall, see the section below.

## Friends' access to your game server

If you run a Minecraft server in the launcher, you can let a specific friend manage that server from their own launcher.
Permissions are given separately for each friend and each server:

- **Start** and **Stop** the server;
- **Console** — see what the server prints;
- **Commands** — type commands in the server console (only together with Console);
- **Network servers** — for a proxy network: also start and stop the servers of that network.

Two more switches apply to this server for all friends at once, and both stay off until you turn them on:

- "Stop while players are online" — without it a friend cannot stop the server while someone is playing;
- "Privileged commands" — without it a friend cannot run `op`, `deop`, `whitelist`, `save-off`, permission-plugin
  commands (`lp`, `pex`) or `sudo`, even hidden inside `execute … run`.

Console commands are Minecraft server commands, not Windows commands: they control the world and the players. These
permissions give no access to your desktop, files or other programs on your computer. A friend can manage the server only while your launcher is running. The friend's launcher shows how the
connection goes: "encrypted" — directly between you, and Shaurma servers cannot see the content; "via Shaurma server" —
actions and console lines pass through a Shaurma server, which can see them. If the connection's protection key
suddenly changes, the launcher shows a warning. Every action by a friend (start, stop, opening the console, each command)
is written to the "Friends activity log" on your computer.

**How to turn off:** by default nobody has any permission. Server page → "Friend access": remove single permissions there,
or press "Pause all access" to block every friend action at once and close open consoles. Removing a friend removes their
permissions.

## Skin service

The Shaurma skin service shows Shaurma skins and capes in the game, also for Microsoft accounts. For this the launcher starts a
small local server on your computer and connects it to Minecraft through authlib-injector. What goes where:

- game sign-in checks for servers (`join`, `hasJoined`) and Minecraft services requests go directly to Mojang/Microsoft;
  your game access token is not sent to Shaurma;
- Shaurma only receives requests for skins and profiles by nickname.

If the local server cannot start, licensed accounts start without it, using only the official services. Accounts without a
licence (offline) get Shaurma skins directly.

The launcher downloads authlib-injector v1.2.8, a separate open-source program (AGPL-3.0) that is not built by this project.
Its SHA-256 is fixed to the value published in the official authlib-injector release and is checked every time.

**How to turn off:** untick the skin service during installation or turn off the Shaurma skin service in Settings. Then
nothing is attached to the game and skin previews are not loaded automatically.

## Cloud copies (Google Drive)

If you sign in with Google in the Cloud section, the builds, servers and world copies you choose go straight from your
computer to your own Google Drive, not through Shaurma servers. The launcher gets your email address and access only to
the files it created on Drive. The sign-in token is stored encrypted on your computer. Passwords and secrets from server
settings are not uploaded. Each version stores the name of the PC and the pack it was sent from.
**How to turn off:** Settings → Storage → Cloud → Disconnect. Copies stay on your Drive: remove them under “Everything in
the cloud” or in Google Drive itself.

A world copy also carries its description: name, icon, the pack or server it came from, game and launcher versions, the mod list
and the computer name. It lets you recognise the world even after the pack is gone.

## AI helpers, logs, Discord

- **AI helpers (translation, review, crash analysis):** the text you submit is sent to Groq or Google Gemini. Before a crash
  log is sent, the launcher removes tokens, session IDs, launch arguments, your nickname, Windows user name, computer name
  and server addresses from it.
  **How to turn off:** crash analysis — Settings → AI crash analysis. The other helpers run only when you press their button.
- **Mascot chat:** ready-made answers work on your PC. Only if you allow "Free chat through AI" in the mascot settings, the last
  messages of the chat, the mascot's name and your pack names are sent to Groq. Off by default.
- **Log sharing:** a game log goes to mclo.gs only when you press the button. Nicknames, UUIDs, tokens, server addresses and
  the PC user name are removed from it first.
- **Discord Rich Presence:** passes the modpack name to the Discord app on your computer, and Discord shows it to your
  friends. **How to turn off:** Settings → Discord Rich Presence.

## Windows Firewall

The installer does not change Windows Firewall and does not ask for administrator rights.

The firewall matters only for playing with friends directly (P2P), without renting a server. If a permission is needed for
that, Windows shows its own standard "Allow access" window, and the decision is yours.

If you press "Cancel" there, Windows creates a rule that blocks the launcher. Then, after a P2P host starts, the launcher
notices it and shows a window with an explanation and an "Open Windows permissions" button. It opens the standard "Allowed
apps" page in Control Panel, where you can tick the boxes next to the launcher. The launcher does not remove block rules
itself and does not bypass company policies; it only tells you about them.

If P2P does not connect and nothing is blocked, the same window has a "Configure Windows access" button. Windows asks for
administrator approval, and the launcher adds two rules (incoming and outgoing) for its own program only, on private and
public networks. The firewall stays on and other rules are not changed. If you decline, nothing changes. You can check the
network at any time: Settings → P2P connection → "Check P2P connection". The uninstaller removes these two rules when run with administrator rights;
otherwise they can be deleted in "Allowed apps" — they apply only to the launcher file.

## Keys built into the launcher

To make AI helpers and CurseForge search work right after installation, release builds include the project's own service
keys for Gemini, Groq and CurseForge. They belong to the project, not to you, and are not connected to your accounts or
data. As in any desktop program, such keys can be read from the file; they open only these public services, not user data
or Shaurma servers. You can enter your own Gemini and CurseForge keys in Settings. Releases are built automatically by
GitHub Actions in this repository; the keys are taken from the repository's secret storage and are not stored in the code.

## Your data and deleting it

- **On your computer:** settings, accounts and modpacks are stored in `%APPDATA%\.shaurm` (the folder name is `.shaurm`).
  Uninstalling the launcher keeps them, so a reinstall picks them up; to remove them, delete this folder.
- **Shaurma account:** Account → Profile → "Delete Shaurma account". For 7 days it can be restored by signing in again;
  after that the account, friends, chat and skin are deleted from the server. Removing an account only from the launcher's
  account list keeps it on the server.
- **Access device record:** Settings → Access → "Unlink this device", or automatically after 180 days of no use.

If something does not work, open an issue in this repository. Do not attach account files or unedited logs to public issues.
Security problems: [security reporting](.github/SECURITY.md).

## Other services' privacy policies

Services you choose to use also see technical connection data such as your IP address, under their own policies:

- Microsoft/Mojang/Xbox sign-in and game services: https://privacy.microsoft.com/privacystatement
- Google sign-in and Gemini (when used): https://policies.google.com/privacy
- Groq (when used): https://groq.com/privacy-policy/
- Modrinth: https://modrinth.com/legal/privacy
- CurseForge: https://www.curseforge.com/legal/privacy-policy
- Discord (when Rich Presence is on): https://discord.com/privacy
