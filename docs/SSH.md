# SSH with seedmix: from install to a daily agent

The whole setup, start to finish: install the tools, make keys from your
own typing, put them on a server, lock the server down, and unlock your
keys once a day instead of once per shell. This is the setup used on
7 December 2026 (OpenSSH 8.9 client, Ubuntu 22.04 servers). Section 9
covers Windows.

The pieces:
- **Your keys:** Ed25519, made by `seedmix-sshkey` from OS randomness mixed
  with your own typing. ssh-keygen isn't involved; the file is encrypted
  with your passphrase exactly as OpenSSH does it.
- **The sessions:** hybrid post-quantum key exchange (sntrup761 with
  X25519) and no NIST curves.
- **Daily use:** one `ssh-agent` for every shell, keys unlocked once and
  forgotten after 10 hours.

In the commands, replace `HOST` with your name for the server (as in
`~/.ssh/config`), `IP` with its address and `USER` with its login.

---

## 1. Install the tools

Once seedmix is in hearth's catalog (after v0.1.0), `hearth install
seedmix` gives you one command, `seedmix`: read `seedmix sshkey` for
`seedmix-sshkey` and `seedmix seed` for `seedmix-seed` below. The
names here are v0.1.0's.

From your own checkout, with no module proxy or checksum service:

```sh
git clone https://github.com/lnd3/seedmix ~/repos/seedmix    # once
cd ~/repos/seedmix && git checkout v0.1.0
GOPROXY=off go install ./cmd/seedmix-sshkey ./cmd/seedmix-seed   # into ~/go/bin
```

- Needs Go 1.26 or newer.
- `GOPROXY=off` builds only from the checkout and your module cache. The
  two dependencies (`golang.org/x/term`, `x/sys`) are checked against the
  repo's `go.sum`. If the cache doesn't have them yet, use
  `GOPROXY=direct GOSUMDB=off` once: they come from their own
  repositories, still checked against `go.sum`.
- Make sure `~/go/bin` is on your `PATH`.

## 2. Make a key per server

```sh
seedmix-sshkey -f ~/.ssh/id2_ed25519_HOST -C HOST
```

1. Type random keys until the bar fills. Which keys and when (to the
   nanosecond) is what gets mixed in. Holding one key, repeating a
   pattern or pasting doesn't count.
2. Stop typing and press Enter.
3. Choose a passphrase (at least 5 characters), twice.
4. The tool writes `id2_ed25519_HOST` (600) and `id2_ed25519_HOST.pub`
   (644) and prints the fingerprint. It never overwrites a file.

Options:
- `-mouse`: move the mouse on a local page instead of typing. The tool
  prints a `127.0.0.1` address; on WSL, Windows' browser reaches it.
- `-a 100`: passphrase hashing rounds (the default). Higher is slower to
  unlock and slower to crack.
- `-no-passphrase`: none at all. Not recommended.

One key per server (and one for GitHub) means removing one never affects
the others.

## 3. Put the public key on the server

While you can still log in the old way:

```sh
ssh-copy-id -f -i ~/.ssh/id2_ed25519_HOST.pub HOST
```

**Keep `-f`.** Without it, ssh-copy-id first tries to log in with the new
key. If `~/.ssh/config` still names the old key for `HOST`, ssh uses that
one too, the login succeeds, and ssh-copy-id wrongly reports "All keys
were skipped because they already exist on the remote system".

By hand, the same thing:

```sh
cat ~/.ssh/id2_ed25519_HOST.pub | ssh HOST 'cat >> ~/.ssh/authorized_keys'
```

**Test with the new key only**, bypassing your config so the old key
can't be the one that works:

```sh
ssh -F /dev/null -o IdentitiesOnly=yes -i ~/.ssh/id2_ed25519_HOST USER@IP true && echo NEW KEY WORKS
```

Keep one session to the server open until section 5 is done.

## 4. Your `~/.ssh/config`

```
Host HOST
  HostName IP
  User USER
  IdentityFile ~/.ssh/id2_ed25519_HOST
  IdentitiesOnly yes

Host github.com
  User git
  IdentityFile ~/.ssh/id2_ed25519_github
  IdentitiesOnly yes

# Last: fills in for every host above.
Host *
  KexAlgorithms sntrup761x25519-sha512@openssh.com,curve25519-sha256,curve25519-sha256@libssh.org
  AddKeysToAgent yes
```

- `IdentityFile` names the **private** key, never the `.pub`.
- `Host *` goes last: ssh uses the first value it finds for each setting,
  so the per-host blocks win and `Host *` fills the rest.
- `KexAlgorithms`: the hybrid post-quantum exchange first, plain X25519 as
  fallback. NIST curves and classic Diffie-Hellman are left out, so they
  can never be negotiated. OpenSSH 8.9 offers the hybrid by default but
  lists it sixth.
- `AddKeysToAgent yes`: see section 7.
- Leave `ForwardAgent` off (the default).

Check:

```sh
chmod 600 ~/.ssh/config
ssh -v HOST true 2>&1 | grep -E "Authenticated|kex: algorithm"
```

You want your `id2_ed25519_HOST` in the first line and
`sntrup761x25519-sha512@openssh.com` in the second. `curve25519-sha256`
there means the server's OpenSSH is older than 8.5.

For GitHub: paste `id2_ed25519_github.pub` into Settings → SSH and GPG
keys, test with `ssh -T git@github.com`, then delete the old key there.

## 5. On the server

In the session you kept open.

**Remove old keys.** Edit `~/.ssh/authorized_keys` and keep only lines
you recognise: your new key. Delete any provider-made key in the
provider's console too, so a rebuild doesn't put it back. Then log in
from a new terminal to confirm the new key alone works.

**New host keys.** The ones from the provider's image were made by
someone else:

```sh
sudo rm /etc/ssh/ssh_host_*
sudo ssh-keygen -A
sudo systemctl restart ssh
ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub     # note this fingerprint
```

**Require the hybrid exchange (optional).** Your client already insists
on it; this makes the server refuse any client that can't:

```sh
sudo install -o root -g root -m 644 /dev/stdin /etc/ssh/sshd_config.d/kex.conf <<'EOF'
KexAlgorithms sntrup761x25519-sha512@openssh.com,curve25519-sha256,curve25519-sha256@libssh.org
EOF
sudo sshd -t && sudo systemctl reload ssh
sudo sshd -T | grep -E "^kexalgorithms|^passwordauthentication"
```

`passwordauthentication` should say `no`. Ubuntu reads
`sshd_config.d/*.conf` first, and sshd keeps the first value it finds,
so the drop-in wins.

## 6. Back on your machine

Forget the old host key and accept the new one only if it matches the
fingerprint you noted:

```sh
ssh-keygen -R HOST; ssh-keygen -R IP
ssh HOST
```

Then remove the old key files:

```sh
shred -u ~/.ssh/OLD_KEY ~/.ssh/OLD_KEY.pub
```

## 7. One agent for every shell

A common `~/.profile` line, `eval $(ssh-agent -s)`, starts a new, empty
agent in every login shell, so each shell asks for passphrases again.
Replace it (and any `trap 'kill $SSH_AGENT_PID' EXIT`, which would kill
the shared agent when one shell closes) with:

```sh
# One ssh-agent shared by every shell; keys expire after 10 hours.
export SSH_AUTH_SOCK="$XDG_RUNTIME_DIR/ssh-agent.sock"
ssh-add -l >/dev/null 2>&1
if [ $? -eq 2 ]; then        # 2 = no agent listening
  rm -f "$SSH_AUTH_SOCK"
  ssh-agent -a "$SSH_AUTH_SOCK" -t 10h >/dev/null
fi
```

Then stop the old agents and open a new terminal:

```sh
pkill -u "$USER" ssh-agent
```

With `AddKeysToAgent yes` (section 4), the first use of each key asks for
its passphrase and hands the unlocked key to the agent; every shell then
uses it without asking until the 10 hours are up. Or unlock them all in
the morning:

```sh
ssh-add ~/.ssh/id2_ed25519_{HOST1,HOST2,github}
```

**Name the private keys.** A glob like `id2_ed25519_*` also matches the
`.pub` files, and ssh-add then treats those as private keys (see
Troubleshooting). If the keys share a passphrase, ssh-add asks once and
tries it on the rest.

- `ssh-add -l` lists what's loaded; `ssh-add -D` unloads everything now.
- `$XDG_RUNTIME_DIR` (`/run/user/<uid>`) is readable by you only and is
  cleared at shutdown. Windows doesn't have it: see section 9.
- While a key is loaded, any program running as you can ask the agent to
  sign with it, but can't copy the key out. The 10-hour limit bounds that.

## 8. Permissions

| Where | Path | Mode |
|---|---|---|
| your machine | `~` | not writable by group or others (755 or 750) |
| | `~/.ssh/` | 700 |
| | private keys `id2_ed25519_*` | 600 |
| | `*.pub` | 644 |
| | `config`, `known_hosts`, `authorized_keys` | 600 |
| server | `/home/USER` | not writable by group or others |
| | `~/.ssh/` | 700 |
| | `~/.ssh/authorized_keys` | 600 |
| | `/etc/ssh/sshd_config.d/kex.conf` | 644, root:root |
| | `/etc/ssh/ssh_host_*_key` | 600, root:root (`ssh-keygen -A` sets it) |

All of it owned by you (or root, on the server). sshd silently refuses
key login when the home folder, `~/.ssh` or `authorized_keys` is writable
by anyone else; `journalctl -u ssh` then shows "bad ownership or modes".

## 9. Windows

Windows has two separate OpenSSH installs, each with its own agent:

- **Git Bash's** (`/usr/bin/ssh`): used by git in Git Bash and by bash
  scripts. Set it up like Linux, with the changes below.
- **Windows' own** (`C:\Windows\System32\OpenSSH`): used by PowerShell
  and cmd.

Both read the same `%USERPROFILE%\.ssh` folder, which is `~/.ssh` in Git
Bash, so the keys and `config` are shared. Only the agents differ.

**Install.** Install Go for Windows, then run section 1's commands in Git
Bash. `go install` puts the tools in `%USERPROFILE%\go\bin`. Add this to
`~/.bashrc`:

```sh
export PATH="$HOME/go/bin:$PATH"
```

**Make keys in a real console.** `seedmix-sshkey` times your typing, so
it needs a console. Git Bash's own window (mintty) doesn't provide one
to Windows programs. Run Git Bash inside Windows Terminal, or prefix the
command with `winpty` in mintty:

```sh
winpty seedmix-sshkey -f ~/.ssh/id2_ed25519_HOST -C HOST
```

The same applies to anything else that asks for a passphrase or reads
keys, such as `persona`.

**Config.** Section 4 works unchanged. Check both ssh's offer the hybrid
key exchange: run `ssh -Q kex | grep sntrup` in Git Bash, and
`ssh -Q kex | findstr sntrup` in PowerShell. Both need OpenSSH 8.5 or
newer; recent Git for Windows and Windows 11 have it.

**The agent, Git Bash.** Section 7's snippet uses `$XDG_RUNTIME_DIR`,
which Windows doesn't have. Put this in `~/.bashrc` instead:

```sh
# One ssh-agent shared by every Git Bash window; keys expire after 10 hours.
export SSH_AUTH_SOCK="$HOME/.ssh/agent.sock"
ssh-add -l >/dev/null 2>&1
if [ $? -eq 2 ]; then        # 2 = no agent listening
  rm -f "$SSH_AUTH_SOCK"
  ssh-agent -a "$SSH_AUTH_SOCK" -t 10h >/dev/null
fi
```

Write `$HOME`, not `~`: inside quotes the shell doesn't expand `~`.
Git Bash emulates the socket with a file in `~/.ssh`. That file holds
the agent's connection secret, so keep `~/.ssh` readable only by you,
which is the default under your Windows profile.

**The agent, PowerShell.** Windows' agent is a service. Start it once, as
administrator, then add the keys as yourself:

```powershell
Get-Service ssh-agent | Set-Service -StartupType Automatic
Start-Service ssh-agent
ssh-add $env:USERPROFILE\.ssh\id2_ed25519_HOST
```

Unlike the Git Bash agent, it keeps added keys across reboots, stored
encrypted for your Windows account, until you remove them with
`ssh-add -D`. Use one agent or the other for a given key, not both.

**Permissions.** chmod has no effect on Windows' access lists. Windows'
ssh refuses keys that other accounts can read: see Troubleshooting for
the `icacls` line.

## Troubleshooting

**"All keys were skipped because they already exist on the remote
system"**, though the key isn't there. Your config's old key logged in
during ssh-copy-id's test. Use `ssh-copy-id -f` (section 3).

**"UNPROTECTED PRIVATE KEY FILE! Permissions 0644 for '….pub' are too
open"**, or at 600, **"Error loading key "….pub": error in libcrypto"**.
A `.pub` file was given where a private key belongs: a glob in `ssh-add`,
`IdentityFile ….pub`, or `ssh -i ….pub`. Name the file without `.pub`,
and put the `.pub` back to 644.

**Private key at 600, still "Permission denied" reading it.** It belongs
to another account, usually because it was copied with `sudo`:
`sudo chown "$USER:$USER" ~/.ssh ~/.ssh/id2_ed25519_*`.

**Modes never stick on WSL.** The file is on the Windows drive
(`/mnt/c/...`), where Linux permissions don't apply. Keep keys in the
Linux side's `~/.ssh`.

**Windows' own ssh (PowerShell).** chmod does nothing; restrict the key
with Windows' access lists:

```powershell
icacls $env:USERPROFILE\.ssh\id2_ed25519_HOST /inheritance:r /grant:r "$($env:USERNAME):(R)"
```

**"unix_listener: cannot bind to path …/ssh-agent.sock: No such file or
directory"**. The folder in `SSH_AUTH_SOCK` doesn't exist. Either `~`
was written inside quotes (`"~/…"` isn't expanded; write `"$HOME/…"`),
or `$XDG_RUNTIME_DIR` is empty, as on Windows and macOS. See section 9.

**Every new shell asks for the passphrase again.** Each shell has its own
agent. Check `echo $SSH_AUTH_SOCK` gives the same path in two shells; if
not, see section 7.

**`kex: algorithm: curve25519-sha256`** instead of sntrup761. The server
runs OpenSSH older than 8.5 (`ssh HOST 'ssh -V'`); the session is still
safe today, just not hybrid.
