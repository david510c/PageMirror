# 🪞 PageMirror

> A universal page downloader that clones modern web pages and flattens them for static hosting on GitHub Pages.

**Use this template to create your own mirror archive of any website!**

[![Use this template](https://img.shields.io/badge/Use%20this%20template-2ea44f?style=for-the-badge&logo=github)](../../generate)

---

## 🚀 Quick Start (3 Steps!)

### Step 1: Create Your Repository

Click the green **"Use this template"** button above to create your own copy.

### Step 2: Run the Setup Wizard

1. In your new repository, go to the **Actions** tab
2. Click **"🚀 Initial Setup"** in the left sidebar
3. Click **"Run workflow"**
4. Enter the URLs you want to mirror (comma-separated):
   ```
   https://example.com, https://cool-site.io
   ```
5. Click **"Run workflow"**

### Step 3: You're Done! 🎉

Wait 2-5 minutes, then visit your mirrored sites at:

```
https://YOUR_USERNAME.github.io/YOUR_REPO_NAME/
```

---

## ✨ Features

| Feature | Description |
|---------|-------------|
| 🎭 **Playwright Rendering** | Captures fully rendered SPAs and JavaScript content |
| 📦 **Complete Assets** | Downloads CSS, JS, images, fonts, videos, and more |
| 🔗 **URL Flattening** | Rewrites all references to local paths |
| 🎨 **CSS Processing** | Recursively downloads fonts and images in stylesheets |
| 📜 **Lazy-Load Support** | Scrolls pages to trigger lazy-loaded content |
| ⚡ **Parallel Downloads** | Fast concurrent fetching with rate limiting |
| 🌐 **Multi-Site** | Mirror multiple sites from one config file |
| 🧙 **Setup Wizard** | One-click configuration for template users |

---

## 📖 Usage Options

### Option A: Setup Wizard ⭐ Recommended

Run the **"🚀 Initial Setup"** workflow in the Actions tab. It automatically:
- ✅ Configures your `sites.txt`
- ✅ Enables GitHub Pages
- ✅ Triggers the first mirror

### Option B: Edit `sites.txt`

1. Edit `sites.txt` directly and add URLs (one per line):
   ```txt
   https://example.com
   https://landing-page.io
   ```
2. Commit and push — the workflow triggers automatically!

### Option C: Manual Workflow Trigger

1. Go to **Actions** → **"Mirror Sites to GitHub Pages"**
2. Click **"Run workflow"**
3. Enter a URL to mirror

### Option D: Run Locally

Requires [Go 1.21+](https://go.dev/dl/) installed.

```bash
# Install dependencies
go mod download

# Install Playwright browser
go run github.com/playwright-community/playwright-go/cmd/playwright install --with-deps chromium

# Mirror a single URL
go run main.go --url "https://example.com" --output ./output

# Or mirror all sites from sites.txt
go run main.go --sites sites.txt --output ./output
```

---

## � How It Works

```
┌─────────────────────────────────────────────────────────┐
│  1. You add URLs to sites.txt (or use Setup Wizard)     │
│                          ↓                              │
│  2. GitHub Actions runs the mirror engine               │
│     • Launches headless Chrome via Playwright           │
│     • Waits for page to fully render (SPAs, JS, etc.)   │
│     • Scrolls to trigger lazy-loaded images             │
│     • Downloads all assets (CSS, JS, images, fonts)     │
│     • Rewrites URLs to point to local files             │
│                          ↓                              │
│  3. Deploys directly to GitHub Pages                    │
│                          ↓                              │
│  4. Your mirrors are live! 🎉                           │
└─────────────────────────────────────────────────────────┘
```

**Important:** Mirrored files are deployed directly to GitHub Pages. They are **not** committed to your repository.

---

## 📁 Output Structure

Your GitHub Pages site will look like this:

```
https://username.github.io/repo-name/
│
├── index.html              ← Landing page listing all sites
│
├── example.com/
│   ├── index.html          ← Mirrored page (URLs rewritten)
│   ├── 404.html            ← SPA fallback
│   └── assets/
│       ├── a1b2c3d4.css
│       ├── e5f6g7h8.js
│       └── i9j0k1l2.png
│
└── other-site.com/
    └── ...
```

---

## 📝 Configuration

### sites.txt Format

```txt
# Comments start with #
# One URL per line

https://example.com
https://landing-page.io
https://portfolio-site.dev
```

### CLI Options

| Option | Default | Description |
|--------|---------|-------------|
| `--url` | — | Mirror a single URL |
| `--sites` | `sites.txt` | File containing URLs to mirror |
| `--output` | `./Mirror` | Output directory |

---

## ⚙️ Manual Setup

If you prefer not to use the Setup Wizard:

1. **Enable GitHub Pages**
   - Go to **Settings** → **Pages**
   - Under "Build and deployment", set **Source** to **"GitHub Actions"**

2. **Add URLs** to `sites.txt`

3. **Commit and push** — the workflow will run automatically

---

## ⚠️ Limitations

| Limitation | Details |
|------------|---------|
| **Authentication** | Cannot access pages behind login walls |
| **Heavy SPAs** | Some highly dynamic sites may not capture fully |
| **Rate Limiting** | Some sites may block rapid asset requests |
| **Legal** | Please respect `robots.txt` and terms of service |

---

## 🤝 Contributing

Contributions are welcome! Feel free to [open an issue](../../issues) or submit a pull request.

---

<p align="center">
  Made with ❤️ for the open-source community<br>
  <a href="../../generate">Use this template</a> · 
  <a href="../../issues">Report Bug</a> · 
  <a href="../../issues">Request Feature</a>
</p>
