// bookscribe: LLM-powered transcription of scanned book pages into unified markdown.
package main

import (
	"context"
	"encoding/base64"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var version = "0.1.0"

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	// Flags
	var (
		output      string
		pattern     string
		combine     bool
		workers     int
		showVersion bool
		showHelp    bool
	)

	flag.StringVar(&output, "o", "transcription.md", "output markdown file")
	flag.StringVar(&output, "output", "transcription.md", "output markdown file")
	flag.StringVar(&pattern, "p", "shot-*.png", "glob pattern for images")
	flag.StringVar(&pattern, "pattern", "shot-*.png", "glob pattern for images")
	flag.BoolVar(&combine, "combine", false, "combine existing .md files without re-processing")
	flag.IntVar(&workers, "w", 4, "number of parallel workers")
	flag.IntVar(&workers, "workers", 4, "number of parallel workers")
	flag.BoolVar(&showVersion, "version", false, "show version")
	flag.BoolVar(&showHelp, "h", false, "show help")
	flag.BoolVar(&showHelp, "help", false, "show help")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `bookscribe - LLM-powered transcription of scanned book pages

Usage:
  bookscribe [flags] [directory]

Arguments:
  directory    Directory containing images (default: current directory)

Flags:
  -o, --output FILE     Output markdown file (default: transcription.md)
  -p, --pattern PAT     Glob pattern for images (default: shot-*.png)
  -w, --workers N       Parallel workers (default: 4)
      --combine         Combine existing .md files only
      --version         Show version
  -h, --help            Show help

Examples:
  bookscribe                              # process current dir
  bookscribe ./scans -p "page-*.png"      # custom pattern
  bookscribe -o book.md ./chapter1        # custom output
  bookscribe --combine                    # merge existing .md files

Environment:
  OPENROUTER_API_KEY    Required. Your OpenRouter API key.
`)
	}

	flag.Parse()

	if showHelp {
		flag.Usage()
		return nil
	}

	if showVersion {
		fmt.Printf("bookscribe %s\n", version)
		return nil
	}

	// Get input directory
	inputDir := "."
	if flag.NArg() > 0 {
		inputDir = flag.Arg(0)
	}

	// Check API key
	apiKey := os.Getenv("OPENROUTER_API_KEY")
	if apiKey == "" && !combine {
		return fmt.Errorf("OPENROUTER_API_KEY environment variable is required")
	}

	// Create client
	client := &OpenRouterClient{
		APIKey: apiKey,
		Model:  "google/gemini-2.0-flash-001",
	}

	if combine {
		return combineOnly(inputDir, pattern, output)
	}

	return processImages(client, inputDir, pattern, output, workers)
}

func processImages(client *OpenRouterClient, inputDir, pattern, output string, workers int) error {
	// Find matching files
	fullPattern := filepath.Join(inputDir, pattern)
	files, err := filepath.Glob(fullPattern)
	if err != nil {
		return fmt.Errorf("invalid pattern: %w", err)
	}

	if len(files) == 0 {
		return fmt.Errorf("no files matching '%s' found in '%s'", pattern, inputDir)
	}

	sort.Strings(files)
	fmt.Printf("Found %d images to process\n", len(files))

	// Process in parallel
	results := make(map[string]string)
	var mu sync.Mutex
	var failedFiles []string

	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup

	ctx := context.Background()

	for _, file := range files {
		wg.Add(1)
		go func(f string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			content, err := processFile(ctx, client, f)
			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				fmt.Printf("✗ %s: %v\n", filepath.Base(f), err)
				results[f] = "_Error processing image._"
				failedFiles = append(failedFiles, f)
			} else {
				fmt.Printf("✓ %s\n", filepath.Base(f))
				results[f] = content

				// Save individual .md file
				mdFile := strings.TrimSuffix(f, filepath.Ext(f)) + ".md"
				os.WriteFile(mdFile, []byte(content+"\n"), 0644)
			}
		}(file)
	}

	wg.Wait()

	// Retry failed files
	for retry := 0; retry < 2 && len(failedFiles) > 0; retry++ {
		fmt.Printf("\nRetrying %d failed files (attempt %d/2)...\n", len(failedFiles), retry+1)
		time.Sleep(2 * time.Second)

		var retryFailed []string
		for _, f := range failedFiles {
			content, err := processFile(ctx, client, f)
			if err != nil {
				fmt.Printf("✗ %s: %v\n", filepath.Base(f), err)
				retryFailed = append(retryFailed, f)
			} else {
				fmt.Printf("✓ %s\n", filepath.Base(f))
				mu.Lock()
				results[f] = content
				mu.Unlock()

				mdFile := strings.TrimSuffix(f, filepath.Ext(f)) + ".md"
				os.WriteFile(mdFile, []byte(content+"\n"), 0644)
			}
		}
		failedFiles = retryFailed
	}

	if len(failedFiles) > 0 {
		fmt.Fprintf(os.Stderr, "\n⚠ Warning: %d files still failed after retries\n", len(failedFiles))
	}

	// Combine results
	fmt.Println("\nCombining into final document...")
	outputPath := filepath.Join(inputDir, output)
	if err := writeOutput(files, results, outputPath); err != nil {
		return fmt.Errorf("failed to write output: %w", err)
	}

	successCount := len(files) - len(failedFiles)
	fmt.Printf("✓ Done: %s (%d/%d images succeeded)\n", output, successCount, len(files))

	return nil
}

func processFile(ctx context.Context, client *OpenRouterClient, path string) (string, error) {
	// Read and encode image
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}

	b64 := base64.StdEncoding.EncodeToString(data)

	// Determine mime type
	ext := strings.ToLower(filepath.Ext(path))
	mimeType := "image/png"
	switch ext {
	case ".jpg", ".jpeg":
		mimeType = "image/jpeg"
	case ".webp":
		mimeType = "image/webp"
	case ".gif":
		mimeType = "image/gif"
	}

	prompt := `Transcribe all text from this image in markdown format:

1. Extract all Korean/English text as markdown
2. If there's a large/prominent title, use ## (heading level 2)
3. If there's a smaller subtitle, use ### (heading level 3)
4. For body text, use regular paragraphs
5. Preserve lists, bold, italic formatting when visible
6. ONLY if there's a diagram, chart, or illustration essential to understanding:
   - Add a brief description in italics like: *[Diagram: description]*
   - Write description in same language as surrounding text
7. Do NOT add alt text for decorative images or page layouts
8. Output ONLY the markdown content, no headers or commentary`

	return client.Vision(ctx, prompt, b64, mimeType)
}

func combineOnly(inputDir, pattern, output string) error {
	// Convert image pattern to md pattern
	mdPattern := pattern
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp", ".gif"} {
		mdPattern = strings.Replace(mdPattern, ext, ".md", 1)
	}

	fullPattern := filepath.Join(inputDir, mdPattern)
	files, err := filepath.Glob(fullPattern)
	if err != nil {
		return fmt.Errorf("invalid pattern: %w", err)
	}

	if len(files) == 0 {
		return fmt.Errorf("no files matching '%s' found", mdPattern)
	}

	sort.Strings(files)
	fmt.Printf("Combining %d markdown files...\n", len(files))

	results := make(map[string]string)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return fmt.Errorf("read %s: %w", f, err)
		}
		results[f] = strings.TrimSpace(string(data))
	}

	outputPath := filepath.Join(inputDir, output)
	if err := writeOutput(files, results, outputPath); err != nil {
		return fmt.Errorf("write output: %w", err)
	}

	fmt.Printf("✓ Combined into %s\n", output)
	return nil
}

func writeOutput(files []string, results map[string]string, outputPath string) error {
	f, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer f.Close()

	f.WriteString("# Text Transcription\n\n")

	for i, file := range files {
		content, ok := results[file]
		if !ok {
			continue
		}
		if i > 0 {
			f.WriteString("\n<!-- PAGE_BREAK -->\n\n")
		}
		f.WriteString(content)
	}

	f.WriteString("\n")
	return nil
}
