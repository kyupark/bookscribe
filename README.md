# bookscribe

LLM-powered transcription of scanned book pages into unified markdown.

Takes sequential page images (screenshots, scans) and uses vision AI to extract text, then combines everything into a single coherent markdown document.

## Installation

### From releases

Download the latest binary for your platform from [Releases](https://github.com/kyupark/bookscribe/releases).

```bash
# macOS (Apple Silicon)
curl -L https://github.com/kyupark/bookscribe/releases/latest/download/bookscribe-darwin-arm64 -o bookscribe
chmod +x bookscribe
sudo mv bookscribe /usr/local/bin/

# macOS (Intel)
curl -L https://github.com/kyupark/bookscribe/releases/latest/download/bookscribe-darwin-amd64 -o bookscribe
chmod +x bookscribe
sudo mv bookscribe /usr/local/bin/

# Linux
curl -L https://github.com/kyupark/bookscribe/releases/latest/download/bookscribe-linux-amd64 -o bookscribe
chmod +x bookscribe
sudo mv bookscribe /usr/local/bin/
```

### From source

```bash
go install github.com/kyupark/bookscribe@latest
```

## Usage

```bash
# Set your OpenRouter API key
export OPENROUTER_API_KEY="your-key-here"

# Process images in current directory (default pattern: shot-*.png)
bookscribe

# Specify directory and pattern
bookscribe ./scans -p "page-*.png"

# Custom output file
bookscribe -o book.md ./chapter1

# Combine existing .md files without re-processing
bookscribe --combine
```

## Flags

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--output` | `-o` | `transcription.md` | Output markdown file |
| `--pattern` | `-p` | `shot-*.png` | Glob pattern for images |
| `--workers` | `-w` | `4` | Parallel workers |
| `--combine` | | `false` | Combine existing .md files only |
| `--version` | | | Show version |
| `--help` | `-h` | | Show help |

## How it works

1. Finds all images matching the pattern in the specified directory
2. Processes each image in parallel using OpenRouter's vision API
3. Extracts text as markdown (preserving headings, lists, formatting)
4. Saves individual `.md` files alongside each image
5. Combines all transcriptions into a single output file

## Environment

| Variable | Required | Description |
|----------|----------|-------------|
| `OPENROUTER_API_KEY` | Yes | Your [OpenRouter](https://openrouter.ai/) API key |

## License

MIT
