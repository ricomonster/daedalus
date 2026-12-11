# daedalus
My utility toolbox

## Installation
 
**1. Clone and enter the repo**
```bash
git clone git@github.com:ricomonster/daedalus.git
cd daedalus
```
 
**2. Build and install**
 
Pick whichever option fits your setup:
 
```bash
# Recommended — installs to ~/.local/bin (no sudo required)
make install
 
# If you use Homebrew (no sudo, already in PATH)
make install INSTALL_DIR=$(brew --prefix)/bin
 
# If you have Go installed (~/go/bin is usually already in PATH)
make install INSTALL_DIR=$(go env GOPATH)/bin
 
# Custom directory
make install INSTALL_DIR=~/bin
```
 
> If the install directory isn't in your `$PATH` yet, the installer will print the exact line to add to your `~/.zshrc` or `~/.bashrc`.
 
**3. Verify**
```bash
daedalus --version
```

## OpenCode Go fallback

`stylus` asks Gemini for a commit message. Set `OPENCODE_GO_API_KEY` to fall back to OpenCode Go when Gemini returns 503 or 429, the request times out, or does not reply within 45s.

`OPENCODE_GO_MODEL` is optional and defaults to `glm-5.3-flash`. Either value can be set in the environment or in `~/.config/daedalus/config`. The environment wins.

A fallback sends the staged diff and file names to OpenCode.
