package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/playwright-community/playwright-go"
	"golang.org/x/net/html"
)

// AssetInfo holds information about a downloaded asset
type AssetInfo struct {
	OriginalURL string
	LocalPath   string
	ContentType string
}

// MirrorEngine is the main engine for mirroring websites
type MirrorEngine struct {
	baseURL     *url.URL
	outputDir   string
	assetsDir   string
	assets      map[string]*AssetInfo
	assetsMutex sync.RWMutex
	httpClient  *http.Client
	maxRetries  int
}

// NewMirrorEngine creates a new mirror engine
func NewMirrorEngine(targetURL, outputDir string) (*MirrorEngine, error) {
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	assetsDir := filepath.Join(outputDir, "assets")
	os.MkdirAll(assetsDir, 0755)

	return &MirrorEngine{
		baseURL:   parsed,
		outputDir: outputDir,
		assetsDir: assetsDir,
		assets:    make(map[string]*AssetInfo),
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return fmt.Errorf("too many redirects")
				}
				return nil
			},
		},
		maxRetries: 3,
	}, nil
}

// hashURL creates a short hash of a URL for filename generation
func hashURL(rawURL string) string {
	hash := sha256.Sum256([]byte(rawURL))
	return hex.EncodeToString(hash[:8])
}

// getFileExtension extracts or determines file extension
func getFileExtension(rawURL string, contentType string) string {
	// Try to get extension from URL path
	parsed, err := url.Parse(rawURL)
	if err == nil {
		ext := path.Ext(parsed.Path)
		if ext != "" && len(ext) <= 6 {
			return ext
		}
	}

	// Fallback to content-type mapping
	switch {
	case strings.Contains(contentType, "javascript"):
		return ".js"
	case strings.Contains(contentType, "css"):
		return ".css"
	case strings.Contains(contentType, "png"):
		return ".png"
	case strings.Contains(contentType, "jpeg"), strings.Contains(contentType, "jpg"):
		return ".jpg"
	case strings.Contains(contentType, "gif"):
		return ".gif"
	case strings.Contains(contentType, "svg"):
		return ".svg"
	case strings.Contains(contentType, "webp"):
		return ".webp"
	case strings.Contains(contentType, "woff2"):
		return ".woff2"
	case strings.Contains(contentType, "woff"):
		return ".woff"
	case strings.Contains(contentType, "ttf"):
		return ".ttf"
	case strings.Contains(contentType, "eot"):
		return ".eot"
	case strings.Contains(contentType, "json"):
		return ".json"
	case strings.Contains(contentType, "xml"):
		return ".xml"
	case strings.Contains(contentType, "ico"):
		return ".ico"
	default:
		return ".bin"
	}
}

// resolveURL resolves a relative URL against the base URL
func (m *MirrorEngine) resolveURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || strings.HasPrefix(rawURL, "data:") || strings.HasPrefix(rawURL, "blob:") {
		return ""
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}

	resolved := m.baseURL.ResolveReference(parsed)
	return resolved.String()
}

// downloadAsset downloads an asset and returns local path
func (m *MirrorEngine) downloadAsset(rawURL string) (*AssetInfo, error) {
	// Check if already downloaded
	m.assetsMutex.RLock()
	if asset, exists := m.assets[rawURL]; exists {
		m.assetsMutex.RUnlock()
		return asset, nil
	}
	m.assetsMutex.RUnlock()

	// Resolve URL
	resolvedURL := m.resolveURL(rawURL)
	if resolvedURL == "" {
		return nil, fmt.Errorf("could not resolve URL: %s", rawURL)
	}

	// Download with retries
	var resp *http.Response
	var lastErr error
	for i := 0; i < m.maxRetries; i++ {
		req, reqErr := http.NewRequest("GET", resolvedURL, nil)
		if reqErr != nil {
			return nil, reqErr
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
		req.Header.Set("Accept", "*/*")

		var err error
		resp, err = m.httpClient.Do(req)
		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(i+1) * 500 * time.Millisecond)
			continue
		}
		if resp.StatusCode == 200 {
			lastErr = nil
			break
		}
		// Non-200 status
		lastErr = fmt.Errorf("got status %d", resp.StatusCode)
		resp.Body.Close()
		resp = nil
		time.Sleep(time.Duration(i+1) * 500 * time.Millisecond)
	}

	if lastErr != nil {
		return nil, fmt.Errorf("failed to download %s: %w", resolvedURL, lastErr)
	}
	if resp == nil {
		return nil, fmt.Errorf("failed to download %s: no response", resolvedURL)
	}
	defer resp.Body.Close()

	// Read content
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read body: %w", err)
	}

	// Generate local filename
	contentType := resp.Header.Get("Content-Type")
	ext := getFileExtension(rawURL, contentType)
	filename := hashURL(rawURL) + ext
	localPath := filepath.Join(m.assetsDir, filename)
	relativePath := "assets/" + filename

	// Write to file
	if err := os.WriteFile(localPath, content, 0644); err != nil {
		return nil, fmt.Errorf("failed to write file: %w", err)
	}

	// If it's CSS, recursively process it for url() references
	if strings.Contains(contentType, "css") || ext == ".css" {
		m.processCSSContent(content, resolvedURL, localPath)
	}

	asset := &AssetInfo{
		OriginalURL: rawURL,
		LocalPath:   relativePath,
		ContentType: contentType,
	}

	m.assetsMutex.Lock()
	m.assets[rawURL] = asset
	m.assetsMutex.Unlock()

	fmt.Printf("  ✓ Downloaded: %s -> %s\n", rawURL[:min(60, len(rawURL))], relativePath)
	return asset, nil
}

// processCSSContent finds and downloads assets referenced in CSS
func (m *MirrorEngine) processCSSContent(content []byte, cssURL string, localPath string) {
	cssText := string(content)
	cssBase, _ := url.Parse(cssURL)

	// Find all url() references
	urlRegex := regexp.MustCompile(`url\(['"]?([^'"\)]+)['"]?\)`)
	matches := urlRegex.FindAllStringSubmatch(cssText, -1)

	replacements := make(map[string]string)

	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		assetURL := strings.TrimSpace(match[1])
		if assetURL == "" || strings.HasPrefix(assetURL, "data:") {
			continue
		}

		// Resolve relative to CSS file
		parsed, err := url.Parse(assetURL)
		if err != nil {
			continue
		}
		resolved := cssBase.ResolveReference(parsed).String()

		// Download the asset
		asset, err := m.downloadAsset(resolved)
		if err != nil {
			fmt.Printf("  ⚠ CSS asset failed: %s\n", assetURL)
			continue
		}

		// Calculate relative path from CSS to asset
		relativePath := "../" + asset.LocalPath
		replacements[match[0]] = fmt.Sprintf("url('%s')", relativePath)
	}

	// Rewrite CSS file with local paths
	if len(replacements) > 0 {
		newCSS := cssText
		for old, new := range replacements {
			newCSS = strings.ReplaceAll(newCSS, old, new)
		}
		os.WriteFile(localPath, []byte(newCSS), 0644)
	}
}

// extractURLsFromHTML parses HTML and extracts all asset URLs
func (m *MirrorEngine) extractURLsFromHTML(htmlContent string) []string {
	var urls []string
	seen := make(map[string]bool)

	doc, err := html.Parse(strings.NewReader(htmlContent))
	if err != nil {
		return urls
	}

	var traverse func(*html.Node)
	traverse = func(n *html.Node) {
		if n.Type == html.ElementNode {
			var attrToCheck []string

			switch n.Data {
			case "link":
				attrToCheck = []string{"href"}
			case "script":
				attrToCheck = []string{"src"}
			case "img":
				attrToCheck = []string{"src", "srcset", "data-src", "data-lazy-src"}
			case "source":
				attrToCheck = []string{"src", "srcset"}
			case "video", "audio":
				attrToCheck = []string{"src", "poster"}
			case "object":
				attrToCheck = []string{"data"}
			case "embed":
				attrToCheck = []string{"src"}
			case "iframe":
				attrToCheck = []string{"src"}
			case "input":
				attrToCheck = []string{"src"}
			case "meta":
				// Check for og:image and similar
				for _, attr := range n.Attr {
					if attr.Key == "property" && (strings.Contains(attr.Val, "image") || strings.Contains(attr.Val, "icon")) {
						attrToCheck = []string{"content"}
						break
					}
				}
			}

			for _, attrName := range attrToCheck {
				for _, attr := range n.Attr {
					if attr.Key == attrName && attr.Val != "" {
						// Handle srcset specially
						if attrName == "srcset" {
							parts := strings.Split(attr.Val, ",")
							for _, part := range parts {
								fields := strings.Fields(part)
								if len(fields) > 0 {
									u := strings.TrimSpace(fields[0])
									if u != "" && !seen[u] {
										seen[u] = true
										urls = append(urls, u)
									}
								}
							}
						} else {
							u := strings.TrimSpace(attr.Val)
							if u != "" && !seen[u] {
								seen[u] = true
								urls = append(urls, u)
							}
						}
					}
				}
			}

			// Check for inline style with url()
			for _, attr := range n.Attr {
				if attr.Key == "style" {
					urlRegex := regexp.MustCompile(`url\(['"]?([^'"\)]+)['"]?\)`)
					matches := urlRegex.FindAllStringSubmatch(attr.Val, -1)
					for _, match := range matches {
						if len(match) >= 2 && !seen[match[1]] {
							seen[match[1]] = true
							urls = append(urls, match[1])
						}
					}
				}
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}

	traverse(doc)

	// Also scan for CSS imports and JS-loaded resources
	cssURLRegex := regexp.MustCompile(`url\(['"]?([^'"\)]+)['"]?\)`)
	matches := cssURLRegex.FindAllStringSubmatch(htmlContent, -1)
	for _, match := range matches {
		if len(match) >= 2 && !seen[match[1]] && !strings.HasPrefix(match[1], "data:") {
			seen[match[1]] = true
			urls = append(urls, match[1])
		}
	}

	return urls
}

// rewriteHTML rewrites all asset URLs in HTML to local paths
func (m *MirrorEngine) rewriteHTML(htmlContent string) string {
	result := htmlContent

	m.assetsMutex.RLock()
	defer m.assetsMutex.RUnlock()

	for originalURL, asset := range m.assets {
		// Escape special regex characters in URL
		escapedURL := regexp.QuoteMeta(originalURL)

		// Replace in href, src, srcset, etc.
		patterns := []string{
			fmt.Sprintf(`href="%s"`, escapedURL),
			fmt.Sprintf(`href='%s'`, escapedURL),
			fmt.Sprintf(`src="%s"`, escapedURL),
			fmt.Sprintf(`src='%s'`, escapedURL),
			fmt.Sprintf(`content="%s"`, escapedURL),
			fmt.Sprintf(`content='%s'`, escapedURL),
			fmt.Sprintf(`url\("%s"\)`, escapedURL),
			fmt.Sprintf(`url\('%s'\)`, escapedURL),
			fmt.Sprintf(`url\(%s\)`, escapedURL),
		}

		replacements := []string{
			fmt.Sprintf(`href="%s"`, asset.LocalPath),
			fmt.Sprintf(`href='%s'`, asset.LocalPath),
			fmt.Sprintf(`src="%s"`, asset.LocalPath),
			fmt.Sprintf(`src='%s'`, asset.LocalPath),
			fmt.Sprintf(`content="%s"`, asset.LocalPath),
			fmt.Sprintf(`content='%s'`, asset.LocalPath),
			fmt.Sprintf(`url("%s")`, asset.LocalPath),
			fmt.Sprintf(`url('%s')`, asset.LocalPath),
			fmt.Sprintf(`url(%s)`, asset.LocalPath),
		}

		for i, pattern := range patterns {
			re := regexp.MustCompile(pattern)
			result = re.ReplaceAllString(result, replacements[i])
		}
	}

	// Also handle any resolved absolute URLs
	for originalURL, asset := range m.assets {
		resolvedURL := m.resolveURL(originalURL)
		if resolvedURL != "" && resolvedURL != originalURL {
			escapedURL := regexp.QuoteMeta(resolvedURL)
			result = regexp.MustCompile(escapedURL).ReplaceAllString(result, asset.LocalPath)
		}
	}

	return result
}

// Mirror performs the complete mirroring operation
func (m *MirrorEngine) Mirror() error {
	fmt.Printf("🚀 Starting mirror of: %s\n", m.baseURL.String())
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// Step 1: Install and launch Playwright
	fmt.Println("\n📦 Installing Playwright...")
	if err := playwright.Install(&playwright.RunOptions{
		Browsers: []string{"chromium"},
	}); err != nil {
		fmt.Printf("⚠ Playwright install warning (may already be installed): %v\n", err)
	}

	pw, err := playwright.Run()
	if err != nil {
		return fmt.Errorf("could not start Playwright: %w", err)
	}
	defer pw.Stop()

	// Step 2: Launch browser
	fmt.Println("🌐 Launching browser...")
	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
	})
	if err != nil {
		return fmt.Errorf("could not launch browser: %w", err)
	}
	defer browser.Close()

	// Step 3: Create context with realistic viewport
	context, err := browser.NewContext(playwright.BrowserNewContextOptions{
		Viewport: &playwright.Size{Width: 1920, Height: 1080},
		UserAgent: playwright.String(
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
		),
	})
	if err != nil {
		return fmt.Errorf("could not create context: %w", err)
	}

	page, err := context.NewPage()
	if err != nil {
		return fmt.Errorf("could not create page: %w", err)
	}

	// Step 4: Navigate to page
	fmt.Println("📄 Loading page...")
	if _, err := page.Goto(m.baseURL.String(), playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateNetworkidle,
		Timeout:   playwright.Float(60000),
	}); err != nil {
		return fmt.Errorf("could not navigate: %w", err)
	}

	// Wait a bit more for any lazy-loaded content
	page.WaitForTimeout(3000)

	// Scroll to trigger lazy loading
	fmt.Println("📜 Triggering lazy-loaded content...")
	page.Evaluate(`
		async () => {
			const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
			const scrollHeight = document.body.scrollHeight;
			const viewportHeight = window.innerHeight;
			for (let i = 0; i < scrollHeight; i += viewportHeight) {
				window.scrollTo(0, i);
				await delay(100);
			}
			window.scrollTo(0, 0);
		}
	`)
	page.WaitForTimeout(2000)

	// Step 5: Get fully rendered HTML
	fmt.Println("📝 Capturing rendered HTML...")
	htmlContent, err := page.Content()
	if err != nil {
		return fmt.Errorf("could not get content: %w", err)
	}

	// Step 6: Extract and download all assets
	fmt.Println("\n📥 Downloading assets...")
	fmt.Println("────────────────────────────────────────────────────")

	urls := m.extractURLsFromHTML(htmlContent)
	fmt.Printf("Found %d asset URLs to process\n\n", len(urls))

	var wg sync.WaitGroup
	semaphore := make(chan struct{}, 10) // Limit concurrent downloads

	for _, rawURL := range urls {
		if strings.HasPrefix(rawURL, "data:") || strings.HasPrefix(rawURL, "blob:") {
			continue
		}

		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			if _, err := m.downloadAsset(u); err != nil {
				// Only log if it's not a skip situation
				if !strings.Contains(err.Error(), "could not resolve") {
					fmt.Printf("  ⚠ Failed: %s (%v)\n", u[:min(50, len(u))], err)
				}
			}
		}(rawURL)
	}

	wg.Wait()

	// Step 7: Rewrite HTML with local paths
	fmt.Println("\n🔧 Rewriting URLs to local paths...")
	rewrittenHTML := m.rewriteHTML(htmlContent)

	// Step 8: Add base tag and clean up
	rewrittenHTML = m.addBaseTag(rewrittenHTML)

	// Step 9: Save final HTML
	outputPath := filepath.Join(m.outputDir, "index.html")
	if err := os.WriteFile(outputPath, []byte(rewrittenHTML), 0644); err != nil {
		return fmt.Errorf("could not write HTML: %w", err)
	}

	// Step 10: Create a simple 404.html for SPA routing
	notFoundPath := filepath.Join(m.outputDir, "404.html")
	notFoundContent := `<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8">
    <title>Redirecting...</title>
    <script>window.location.href = './';</script>
</head>
<body>
    <p>Redirecting to main page...</p>
</body>
</html>`
	os.WriteFile(notFoundPath, []byte(notFoundContent), 0644)

	m.assetsMutex.RLock()
	assetCount := len(m.assets)
	m.assetsMutex.RUnlock()

	fmt.Println("\n━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	fmt.Printf("✅ Mirror complete!\n")
	fmt.Printf("   📁 Output: %s\n", m.outputDir)
	fmt.Printf("   📄 HTML: index.html\n")
	fmt.Printf("   📦 Assets: %d files\n", assetCount)
	fmt.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	return nil
}

// addBaseTag adds a base tag to ensure relative URLs work correctly
func (m *MirrorEngine) addBaseTag(htmlContent string) string {
	// Check if there's already a base tag
	if strings.Contains(strings.ToLower(htmlContent), "<base") {
		return htmlContent
	}

	// Add base tag after <head>
	headRegex := regexp.MustCompile(`(?i)(<head[^>]*>)`)
	return headRegex.ReplaceAllString(htmlContent, `$1<base href="./">`)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func main() {
	// CLI Flags
	singleURL := flag.String("url", "", "Single URL to mirror")
	sitesFile := flag.String("sites", "sites.txt", "File containing URLs to mirror (one per line)")
	outputDir := flag.String("output", "./Mirror", "Base output directory")
	flag.Parse()

	var urls []string

	// If single URL provided, use it
	if *singleURL != "" {
		urls = append(urls, *singleURL)
	} else {
		// Otherwise read from sites.txt
		file, err := os.Open(*sitesFile)
		if err != nil {
			fmt.Printf("⚠ Could not open %s: %v\n", *sitesFile, err)
			fmt.Println("Usage: go run main.go --url <URL> [--output <dir>]")
			fmt.Println("   or: Add URLs to sites.txt (one per line)")
			os.Exit(1)
		}
		defer file.Close()

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			// Skip empty lines and comments
			if line != "" && !strings.HasPrefix(line, "#") {
				urls = append(urls, line)
			}
		}
	}

	if len(urls) == 0 {
		fmt.Println("❌ No URLs to mirror!")
		fmt.Println("Usage: go run main.go --url <URL> [--output <dir>]")
		fmt.Println("   or: Add URLs to sites.txt (one per line)")
		os.Exit(1)
	}

	// Create base output directory
	os.MkdirAll(*outputDir, 0755)

	// Process each URL
	for i, targetURL := range urls {
		fmt.Printf("\n\n╔══════════════════════════════════════════════════════╗\n")
		fmt.Printf("║ Processing URL %d of %d                                  \n", i+1, len(urls))
		fmt.Printf("╚══════════════════════════════════════════════════════╝\n")

		// Create output subdirectory based on URL domain
		parsed, err := url.Parse(targetURL)
		if err != nil {
			fmt.Printf("❌ Invalid URL: %s\n", targetURL)
			continue
		}

		// Create subdirectory for each site
		siteDir := filepath.Join(*outputDir, sanitizeDirName(parsed.Host))
		os.MkdirAll(siteDir, 0755)

		engine, err := NewMirrorEngine(targetURL, siteDir)
		if err != nil {
			fmt.Printf("❌ Failed to create engine: %v\n", err)
			continue
		}

		if err := engine.Mirror(); err != nil {
			fmt.Printf("❌ Mirror failed: %v\n", err)
		}
	}

	fmt.Println("\n\n🎉 All done!")
}

// sanitizeDirName creates a safe directory name from a hostname
func sanitizeDirName(name string) string {
	// Replace unsafe characters
	safe := regexp.MustCompile(`[^a-zA-Z0-9\-_.]`).ReplaceAllString(name, "_")
	return safe
}