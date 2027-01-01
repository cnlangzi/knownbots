# knownbots

[![Go Reference](https://pkg.go.dev/badge/github.com/cnlangzi/knownbots.svg)](https://pkg.go.dev/github.com/cnlangzi/knownbots)
[![Go Report Card](https://goreportcard.com/badge/github.com/cnlangzi/knownbots)](https://goreportcard.com/report/github.com/cnlangzi/knownbots)

**KnownBots** is a high-performance Go library for verifying search engine crawlers and identifying legitimate bots. It protects your web services from bot impersonation by validating User-Agent strings and IP addresses through RDNS lookups and IP range verification.

## Why KnownBots?

**The Problem**: Malicious actors can easily spoof User-Agent strings to impersonate legitimate search engine bots (Googlebot, Bingbot, etc.) to bypass rate limits, scrape content, or exploit bot-specific logic.

**The Solution**: KnownBots performs **cryptographic-strength verification** by:
1. **Matching User-Agent markers** (case-sensitive word boundaries)
2. **Verifying IP ownership** through reverse DNS lookups or official IP ranges
3. **Caching results** to avoid expensive DNS queries on subsequent requests

## Key Features

### 🚀 High Performance
- **Lock-free reads** via `atomic.Pointer[T]` for bot configuration and RDNS cache
- **Zero-allocation hot paths** using `netip.Prefix` for IP matching
- **Byte-level indexing** for a fast bot lookup (the longest marker that matches wins)
- **Copy-on-Write caching** optimized for read-heavy workloads (1-20 writes/day)
- **Embedded bots** - 80 built-in configs compiled into binary (no file I/O at startup)
- **Optional UA classification** - Disabled by default for maximum performance
- **Logging control** - Disable log output via `knownbots.EnableLog = false`

### 🔒 Security First
- **Case-sensitive matching** prevents forgery attempts (official bots use fixed casing)
- **Word boundary validation** prevents partial matches (e.g., "MyGooglebot" won't match)
- **LRU fail cache** for fast rejection of known-bad IPs (1000 entry limit)
- **Browser detection** distinguishes legitimate users from suspicious bot-like patterns (opt-in)

### 📦 Production Ready
- **Persistent RDNS cache** survives restarts (file-based storage)
- **Background scheduler** automatically refreshes IP ranges from official URLs
- **Graceful degradation** (cache persistence failures don't affect runtime)
- **Comprehensive tests** with benchmarks for the 80-configuration registry

### 🌍 Extensible
- **YAML-based configuration** for easy bot additions (no code changes)
- **Pluggable verification** supports both IP ranges and RDNS verification
- **Official source integration** automatically downloads and updates IP lists

## Installation

```bash
go get github.com/cnlangzi/knownbots
```

**Requirements**: Go 1.21+

## Quick Start

### Basic Usage

```go
package main

import (
    "fmt"
    "log"

    "github.com/cnlangzi/knownbots"
)

func main() {
    // Initialize validator (starts background scheduler)
    v, err := knownbots.New()
    if err != nil {
        log.Fatal(err)
    }
    defer v.Close()

    // Verify a bot claim
    result := v.Validate(
        "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
        "66.249.66.1",
    )

    fmt.Printf("Status: %d\n", result.Status)          // 1 (StatusVerified)
    fmt.Printf("IsBot: %t\n", result.IsBot)              // true
    fmt.Printf("Bot Name: %s\n", result.BotName)        // "googlebot"
    fmt.Printf("Bot Kind: %s\n", result.BotKind)        // "SearchEngine"
}
```

### HTTP Middleware Example

```go
func BotVerificationMiddleware(v *knownbots.Validator) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            ua := r.Header.Get("User-Agent")
            ip := r.RemoteAddr // In production, extract from X-Forwarded-For

            result := v.Validate(ua, ip)

            // Block fake bots (claims to be bot but IP not verified)
            if result.IsBot && result.Status != knownbots.StatusVerified {
                http.Error(w, "Forbidden: Bot verification failed", http.StatusForbidden)
                return
            }

            // Add verification metadata to request context
            ctx := context.WithValue(r.Context(), "botVerified", result)
            next.ServeHTTP(w, r.WithContext(ctx))
        })
    }
}
```

### Configuration Options

```go
v, err := knownbots.New(
    knownbots.WithRoot("./custom-bots"),    // Custom bot config directory
    knownbots.WithFailLimit(5000),          // Failed lookup cache size
    knownbots.WithClassifyUA(),             // Enable UA classification (disabled by default)
)

// Disable logging to reduce console pollution (e.g., in benchmarks)
knownbots.EnableLog = false
```

## Configuration

### Directory Structure

```
bots/
├── conf.d/              # Bot configurations (YAML)
│   ├── googlebot.yaml
│   ├── bingbot.yaml
│   └── ...
├── googlebot/           # Bot-specific data (auto-created)
│   ├── rdns.txt        # Persistent RDNS cache
│   └── ips.txt         # Downloaded IP ranges
└── ...
```

### Bot Configuration (YAML)

```yaml
name: googlebot
ua: "Googlebot"                           # EXACT casing required (case-sensitive)
urls:                                      # Official IP list URLs (auto-downloaded)
  - "https://www.gstatic.com/ipranges/google.json"
custom:                                    # Static CIDR ranges (always checked)
  - "66.249.64.0/19"
asn:                                       # ASN numbers for verification (optional)
  - 15169
domains:                                   # Verified RDNS domains
  - "googlebot.com"
  - "google.com"
rdns: true                             # Enable RDNS verification (false = IP-only)
```

**Important**:
- User-Agent markers (`ua`) are **case-sensitive**. Official bots use fixed casing (e.g., "Googlebot", never "googlebot"). This prevents forgery attempts where attackers alter casing to bypass detection.
- Set `rdns: false` for bots that only need IP range verification (faster, no DNS queries)
- ASN verification is optional and provides faster IP ownership verification (~35ns) compared to RDNS (~450ns) for bots with official ASN registrations

### Parser Selection

Choose the correct parser based on the IP list format:

| Format | JSON Example | Parser |
|--------|--------------|--------|
| **Google-style** | `{"prefixes": [{"ipv4Prefix": "1.2.3.4/24"}]}` | `google` |
| **OpenAI-style** | `{"prefixes": [{"prefix": "1.2.3.4/24"}]}` | `openai` |
| **Plain text** | `1.2.3.4/24` or `172.16.0.5` | `txt` |
| **GitHub-style** | `{"hooks": ["1.2.3.4/24"], "web": [...]}` | `github` |
| **Stripe-style** | `{"WEBHOOKS": ["3.18.12.63"]}` | `stripe` |
| **UptimeRobot-style** | `{"prefixes": [{"ip_prefix": "1.2.3.4/24"}]}` | `uptimerobot` |
| **Ahrefs-style** | `{"ips": [{"ip_address": "1.2.3.4"}]}` | `ahrefs` |
| **Amazon-style** | a page that holds `{"prefixes": [...]}` or plain addresses | `amazon` |

A bot without a `parser:` key is read as plain text.

### User-Agent Matching Rules

1. **Case-sensitive**: Use exact casing from official documentation
   - ✅ Correct: `ua: "Googlebot"` or `ua: "bingbot"`
   - ❌ Wrong: `ua: "googlebot"` or `ua: "BINGBOT"`

2. **Match type**: Word boundary matching (not substring)
   - `ua: "Googlebot"` matches: `Googlebot/2.1`, `Mozilla/5.0 (compatible; Googlebot/2.1; ...)`
   - `ua: "Googlebot"` does NOT match: `MyGooglebot`, `GooglebotPro`
   - a hyphen is a boundary: `AdsBot-Google-Mobile` holds the word `AdsBot`

3. **The longest marker wins**: when several markers match the same User-Agent,
   the more specific bot is the answer.
   - `AdsBot-Google-Mobile` wins over `AdsBot`
   - `OAI-AdsBot` wins over `AdsBot`
   - `SemrushBot-SI` wins over `SemrushBot`

4. **Special bots**: Some bots don't use Mozilla prefix
   - `ua: "GPTBot"` (OpenAI)
   - `ua: "curl"` (CLI tool)

## How It Works

### Verification Flow

```
┌─────────────────────────────────────────────────────────────┐
│                     Incoming Request                         │
│                  (User-Agent + IP Address)                   │
└─────────────────┬───────────────────────────────────────────┘
                  │
                  ▼
         ┌────────────────────┐
         │  UA Matches Bot?   │──No──▶ Classify UA Type
         └────────┬───────────┘        (Browser/Suspicious/Unknown)
                  │ Yes                         │
                  ▼                             ▼
         ┌────────────────────┐        Return: IsBot=false
         │  Check IP Ranges   │        (legitimate browser)
         │  (CIDR matching)   │
         └────────┬───────────┘
                  │
                  ├─ Hit ──▶ Return: verified
                  │
                  ├─ Miss + asn empty ──▶ Check RDNS
                  │
                  ├─ Miss + asn defined ──▶ Check ASN
                  │                              │
                  │                              ├─ Hit ──▶ Return: verified
                  │                              │
                  │                              └─ Miss ──▶ Check RDNS
                  │
                  ▼
         ┌────────────────────┐
         │   Bot.RDNS=true?   │──No──▶ Return: failed
         └────────┬───────────┘        (IP-only bot, no DNS check)
                  │ Yes
                  ▼
         ┌────────────────────┐
         │  Check Fail Cache  │──Hit──▶ Return: failed
         │  (LRU, 1000 IPs)   │        (known fake bot)
         └────────┬───────────┘
                  │ Miss
                  ▼
         ┌────────────────────┐
         │ Check RDNS Cache   │──Hit──▶ Domain match?
         │  (persistent)      │         Yes: verified
         └────────┬───────────┘         No: failed
                  │ Miss
                  ▼
         ┌────────────────────┐
         │ Queue RDNS Lookup │──▶ Background pool
         │ (never blocks the  │    (32 workers, 1024 slots)
         │  request)          │         │
         └────────┬───────────┘         ├─ confirmed → cache → verified
                  │                     └─ no record → fail cache → failed
                  ▼
         Return: pending
```

The reverse lookup never runs on the request path: a request that meets a cold
cache answers `StatusPending` and the lookup is queued for the background
pool. The pool confirms the name of the address in the forward direction — a
name that does not resolve back to the address does not belong to the crawler.

### Background Scheduler (Every 24h)

The published lists of the bots are downloaded concurrently, at most 8 downloads
in flight: the registry holds 53 crawlers that are backed by a published list.
A vendor that fails is logged and keeps the address space its bot had.

```
┌─────────────────────────────────────────────────────────────┐
│                    Background Scheduler                      │
└─────────────────┬───────────────────────────────────────────┘
                  │
        ┌─────────┴─────────┬──────────┐
        │                   │          │
        ▼                   ▼          ▼
  ┌──────────┐      ┌──────────────┐ ┌──────────┐
  │ Refresh  │      │ Update ASN   │ │ Prune &  │
  │ IP Lists │      │ Data         │ │ Save     │
  │ (HTTP)   │      │ (RIPE API)   │ │ RDNS     │
  └──────────┘      └──────────────┘ │ Cache    │
        │                   │        │ (rdns=true) │
        ▼                   ▼        └──────────┘
  Update memory      Update cache          │
  Persist to file    Persist to file       ▼
                     (per-bot dir)    Remove invalid
                                        Persist to file
```

## Performance

### Benchmarks (80 configurations, Intel i7-3537U @ 2.00GHz)

Measured with `go test -bench=. -benchmem`:

| Operation | Time/op | Allocs/op | Notes |
|-----------|---------|-----------|-------|
| **UA matching (hit first)** | 1069ns | 0 | Byte index + word boundary check |
| **UA matching (hit middle)** | 645ns | 0 | Worst case: mid-list match |
| **UA matching (hit last)** | 656ns | 0 | The marker is at the end of the registry |
| **UA matching (miss)** | 967ns | 0 | Full scan of the User-Agent |
| **Validate (IP range hit)** | 756ns | 1 | Radix tree CIDR matching |
| **Validate (browser UA)** | 1775ns | 0 | UA classification |
| **Validate (unknown bot UA)** | 213ns | 0 | Classification disabled (default) |
| **Validate (IP range check)** | 26ns | 0 | Radix tree lookup alone |
| **Validate (ASN hit)** | 35ns | 1 | O(1) Patricia tree lookup |
| **Validate (RDNS hit)** | 450ns | 0 | Cache lookup + domain match |
| **Validate (cold RDNS)** | 0ns | 0 | The lookup runs in the background |

**Key Insight**: Verification priority is IP ranges → ASN → RDNS. ASN verification (~35ns) is faster than RDNS cache lookup (~450ns) and ideal for bots with official ASN registrations. A request never waits for the network: the reverse lookup of a cold cache is queued for the background pool and the request answers `StatusPending`.

### Scalability

| Bot Count | Index Benefit | Recommended Index |
|-----------|---------------|-------------------|
| < 20 bots | Minimal (2x) | Single byte (current) |
| 20-50 bots | Significant (4-5x) | Single byte (current) |
| > 50 bots | Critical (10x+) | Single byte (current) |

The index holds the bots whose marker starts with the byte of the position,
sorted by the descending length of their marker, so the longest marker that
matches wins. The registry is ordered by the ascending name of the bots, so
the match of a User-Agent is the same in every process.

## API Reference

### Types

```go
type Validator struct { /* ... */ }

type Result struct {
    BotName string       // Bot name (e.g., "googlebot")
    BotKind BotKind      // Kind of the bot (e.g., "SearchEngine")
    IsBot   bool         // True if UA matches any bot or looks bot-like
    Status  ResultStatus // StatusVerified | StatusPending | StatusFailed | StatusUnknown
}

type ResultStatus int
const (
    StatusUnknown  ResultStatus = 0 // Not a bot (normal browser)
    StatusVerified ResultStatus = 1 // IP verified successfully
    StatusPending  ResultStatus = 2 // The reverse DNS is looked up in the background
    StatusFailed   ResultStatus = 3 // IP not matched, suspected fake bot
)
```

### Methods

```go
// New creates a validator with background scheduler
func New(opts ...Option) (*Validator, error)

// Validate verifies User-Agent and IP address
func (v *Validator) Validate(ua, ip string) Result

// Close stops background scheduler and the pool of the reverse lookups
func (v *Validator) Close() error
```

### Status values

| Status | Meaning |
|--------|---------|
| `StatusVerified` (1) | The marker matched and the address belongs to the bot |
| `StatusPending` (2) | The marker matched, the reverse DNS of the address is looked up in the background |
| `StatusFailed` (3) | The marker matched but the address does not belong to the bot |
| `StatusUnknown` (0) | The User-Agent names no bot of the registry |

### Options

```go
// WithRoot sets custom bot directory (default: "./bots")
func WithRoot(dir string) Option

// WithFailLimit sets failed lookup cache size (default: 1000)
func WithFailLimit(limit int) Option

// WithClassifyUA enables the classification of the User-Agents that name no
// bot of the registry (disabled by default)
func WithClassifyUA() Option
```

### Loading the registry

```go
// Load reads the registry of the bots: the embedded definitions and the
// definitions of the operator in "<dir>/conf.d".
func Load(dir string) ([]*Bot, error)
```

A definition of the operator that cannot be read or parsed, or that lacks a
name or a marker, is skipped and logged — a typo in a file of the host must
not take the host down.

## Real-World Use Cases

### 1. Rate Limiting
```go
// Apply different rate limits for verified bots vs browsers
result := validator.Validate(ua, ip)
if result.Status == knownbots.StatusVerified {
    limiter = rateLimits.Bot  // Generous: 10/sec
} else if result.IsBot {
    limiter = rateLimits.FakeBot  // Strict: 1/min
} else {
    limiter = rateLimits.Browser  // Normal: 5/sec
}
```

### 2. Analytics Exclusion
```go
// Exclude verified bots from user analytics
result := validator.Validate(ua, ip)
if !result.IsBot || result.Status != knownbots.StatusVerified {
    analytics.Track(userID, event)
}
```

### 3. SEO Testing
```go
// Allow verified Googlebot to bypass feature flags
result := validator.Validate(ua, ip)
if result.BotName == "googlebot" && result.Status == knownbots.StatusVerified {
    features.EnableAll()  // Show production content for indexing
}
```

### 4. Content Protection
```go
// Block fake bots from scraping paywalled content
result := validator.Validate(ua, ip)
if result.IsBot && result.Status != knownbots.StatusVerified {
    return http.StatusForbidden  // Suspected scraper
}
```

## Supported Bots (Built-in Configs)

The module ships **80 built-in configurations**. They are a verbatim copy of
the [`conf.d/`](https://github.com/cnlangzi/knownbots-rust/tree/main/conf.d)
directory of [`cnlangzi/knownbots-rust`](https://github.com/cnlangzi/knownbots-rust)
on branch `main`, which is the source of truth for the built-in registry:

- **Search engines**: Applebot, Baiduspider, Bingbot, DuckDuckBot, FeedFetcher,
  Googlebot, Google-InspectionTool, GoogleOther, GoogleProducer, MojeekBot,
  SeznamBot, ShapBot, Sogou, YandexBot, Yeti, YouBot
- **AI assistants**: Amzn-SearchBot, Amzn-User, ChatGPT-User, Claude-SearchBot,
  Claude-User, DuckAssistBot, Google-Agent, Google-CloudVertexBot,
  Google-GeminiNotebook, Google-Pinpoint, Google-Read-Aloud, Kimi-SearchBot,
  Kimi-User, Meta-ExternalFetcher, Meta-WebIndexer, MistralAI-Index,
  MistralAI-User, OAI-SearchBot, Perplexity-User
- **AI training**: Amazonbot, Bytespider, CCBot, ClaudeBot, GPTBot, HySpider,
  KimiBot, Meta-ExternalAgent, PerplexityBot, PetalBot
- **SEO**: AhrefsBot, DataForSeoBot, Google-Storebot, MJ12bot, SemrushBot,
  SemrushBot-BA, SemrushBot-SI, SemrushBot-SWA, SEOkicks, SiteAuditBot,
  Sitebulb, SplitSignalBot
- **Social media**: Discordbot, facebookexternalhit, Google-CWS,
  GoogleMessages, LinkedInBot, Pinterestbot, redditbot, Slackbot, TelegramBot,
  Twitterbot, WhatsApp
- **Monitoring**: AdsBot, AdsBot-Google-Mobile, APIs-Google,
  Cloudflare-Healthchecks, Google-Site-Verification, HetrixTools,
  Mediapartners-Google, OAI-AdsBot, Pingdom, UptimeRobot
- **Security**: CensysInspect, Google-Safety

Do not edit files in `bots/conf.d/` by hand: the directory is synced from the
source of truth. To update the built-in definitions:

```bash
make bots-sync
```

To check that `bots/conf.d/` matches the source of truth (the same check runs
in CI on pushes, pull requests, a daily schedule and manual dispatch):

```bash
make bots-check
```

**Need more bots?** A removed or missing bot can be re-added through
`<root>/conf.d/` (default `./bots/conf.d/`) - no code changes required. Custom
definitions override built-ins with the same name.

See [`bots/conf.d/googlebot.yaml`](bots/conf.d/googlebot.yaml) for configuration examples.

## Testing

```bash
# Run all tests
go test ./...

# Run only unit tests (skip integration tests)
go test -short ./...

# Run benchmarks
go test -bench=. -benchmem

# Run specific test
go test -v -run ^TestValidator$

# Coverage report
go test -cover ./...
```

**Integration Tests**: The project includes integration tests that verify parsing of real API responses from:
- GoogleBot: 307 prefixes
- Bingbot: 28 prefixes
- GPTBot: 21 prefixes
- GitHub: 50 prefixes
- Stripe: 12 IPs
- UptimeRobot: 116 prefixes
- Applebot: 12 prefixes

## Architecture Decisions

### Why atomic.Pointer[T] instead of RWMutex?
Bot configurations change rarely (on reload/schedule, 1-20x/day) but are read on every request (1000s/sec). `atomic.Pointer[T]` provides:
- **Lock-free reads** - single atomic load, no lock acquisition overhead
- **Readers never block** - writes don't wait for readers, readers don't wait for writes (Copy-on-Write)
- **Consistent performance** - no priority inversion or cache line contention from lock operations

Consistent sub-microsecond performance for read-heavy workloads.

### Why case-sensitive UA matching?
Official bots use **fixed casing** ("Googlebot", never "googlebot"). Case variations indicate forgery. Case-sensitive matching:
1. Rejects fakes at first stage (no expensive DNS queries)
2. 4x faster than case-insensitive (16ns vs 67ns)
3. Improves both security and performance

### Why Copy-on-Write cache?
RDNS cache sees 1-20 new IPs per day but 1000s of reads per second (99.99% read ratio). Copy-on-Write with atomic swap provides:
- Zero-allocation reads (no locking)
- Safe concurrent access
- Simple implementation (vs lock-free data structures)

### Why byte-level index?
A linear scan of the registry grows with the number of configurations. The single-character index holds the bots whose marker starts with the byte of the position, sorted by the descending length of their marker, so the scan of a User-Agent stops at the first position that matches and the longest marker wins. The index costs a few kilobytes for the 80 configurations of the registry.

### Why Bot method encapsulation?
IP and ASN lifecycle operations (load, refresh, persist) are shared between initialization and the background scheduler. Encapsulating these as `Bot` methods:
- **Eliminates duplicate code** - the start of the validator and the scheduler call the same `initIPs`, `refreshIPs`, `initASN`, and `refreshASN` methods
- **Centralizes state** - IPTree and ASN cache pointers live on the `Bot` struct, making ownership clear
- **Improves testability** - Each lifecycle method can be unit tested in isolation
- **Enables future extensions** - New verification methods (e.g., BGP feeds) can follow the same pattern

Example Bot methods:
```go
func (b *Bot) initIPs(path string)                       // Load cached prefixes from file
func (b *Bot) refreshIPs(ctx context.Context, http *http.Client, root string) // Download and persist new prefixes
func (b *Bot) initASN(store *asn.Store)        // Load ASN cache with fallback to API
func (b *Bot) refreshASN(store *asn.Store)     // Refresh ASN prefixes from API
```

## Adding New Bots

Adding a custom bot requires **no code changes** - just create a YAML
configuration file in `<root>/conf.d/` (default `./bots/conf.d/`). The built-in
list itself is synced from the source of truth `cnlangzi/knownbots-rust`; see
`make bots-sync` and `make bots-check` above.

### Step 1: Choose Verification Method

| Method | When to Use | Example |
|--------|-------------|---------|
| **URL + Parser** | Bot has official JSON/TXT IP list | Googlebot, Bingbot, GPTBot |
| **ASN** | Bot has official ASN registration | Cloudflare (AS13335), Google (AS15169) |
| **RDNS Only** | No official IP list, verify via DNS | Baidu, Yandex |

### Step 2: Create Configuration File

Create `<root>/conf.d/newbot.yaml`:

```yaml
# Case 1: Bot with official JSON IP list (RECOMMENDED)
kind: SearchEngine        # Category: SearchEngine, SocialMedia, Tool, etc.
name: newbot              # Unique identifier (used in results)
parser: google            # Parser: google, openai, txt, github, stripe, amazon, ahrefs, uptimerobot
ua: "NewBot"              # User-Agent fragment (case-sensitive!)
urls:
  - "https://example.com/bot-ips.json"

# Case 2: Bot with ASN verification (fastest option)
kind: SearchEngine
name: newbot
ua: "NewBot"
asn:
  - 12345                # ASN number (fetched from RIPE API)

# Case 3: Bot with RDNS verification only (no official IP list)
kind: SearchEngine
name: newbot
ua: "NewBot"
domains:
  - "newbot.example.com"
rdns: true
```

### Step 3: Configure Parser

Choose the correct parser based on the IP list format:

**Google-style** (`ipv4Prefix`/`ipv6Prefix` fields):
```json
{"prefixes": [{"ipv4Prefix": "1.2.3.4/24"}, {"ipv6Prefix": "2001:db8::/32"}]}
```
Parser: `google`

**OpenAI-style** (`prefix` field):
```json
{"prefixes": [{"prefix": "1.2.3.4/24"}]}
```
Parser: `openai`

**Plain text** (one CIDR or individual IP per line):
```
1.2.3.4/24
5.6.7.8/24
172.16.0.5
```
Parser: `txt` (converts individual IPs to /32 or /128 CIDR notation)

**GitHub-style** (`hooks`, `web`, `api` string arrays):
```json
{"hooks": ["192.30.252.0/22"], "web": ["192.30.252.0/22"], "api": ["192.30.252.0/22"]}
```
Parser: `github`

**Stripe-style** (`WEBHOOKS` array with individual IPs):
```json
{"WEBHOOKS": ["3.18.12.63", "3.130.192.231", "13.235.14.237"]}
```
Parser: `stripe` (converts individual IPs to /32 or /128 CIDR notation)

### Step 4: Restart Validator

To apply new bot configurations, restart your application or recreate the Validator:

```go
// Create a new validator with updated bots
v, err := knownbots.New(knownbots.WithRoot("./bots"))
if err != nil {
    log.Fatal(err)
}
defer v.Close()
```

### Step 5: Verify

```go
result := v.Validate(
    "Mozilla/5.0 (compatible; NewBot/1.0; +https://example.com/bot)",
    "1.2.3.4",
)

fmt.Printf("Status: %d\n", result.Status)      // 1 (StatusVerified)
fmt.Printf("IsBot: %t\n", result.IsBot)        // true
fmt.Printf("Bot Name: %s\n", result.BotName)  // "newbot"
```

### Example Configurations

**Googlebot (official JSON, fast verification)**:
```yaml
kind: SearchEngine
name: googlebot
parser: google
ua: "Googlebot"
urls:
  - "https://www.gstatic.com/ipranges/google.json"
```

**Bingbot (official JSON)**:
```yaml
kind: SearchEngine
name: bingbot
parser: google
ua: "bingbot"
urls:
  - "https://www.bing.com/toolbox/bingbot.json"
```

**GPTBot (OpenAI uses Google-style JSON)**:
```yaml
kind: AiTraining
name: gptbot
parser: google
ua: "GPTBot"
urls:
  - "https://openai.com/gptbot.json"
```

**Applebot (official JSON from developer.apple.com)**:
```yaml
kind: SearchEngine
name: applebot
parser: google
ua: "Applebot"
urls:
  - "https://search.developer.apple.com/applebot.json"
```

**GitHub Webhooks**:
```yaml
kind: Tool
name: github
parser: github
ua: "GitHub-Hookshot"
urls:
  - "https://api.github.com/meta"
```

**Stripe Webhooks**:
```yaml
kind: Tool
name: stripe
parser: stripe
ua: "Stripe"
urls:
  - "https://stripe.com/files/ips/ips_webhooks.json"
```

**UptimeRobot (plain text with individual IPs)**:
```yaml
kind: Monitoring
name:uptimerobot
parser: txt
ua: "UptimeRobot"
urls:
  - "https://uptimerobot.com/inc/files/ips/IPv4.txt"
```

**Baidu (RDNS only, no official IP list)**:
```yaml
kind: SearchEngine
name: baiduspider
ua: "Baiduspider"
domains:
  - "baidu.com"
  - "baidu.jp"
rdns: true
```

**Yandex (RDNS only)**:
```yaml
kind: SearchEngine
name: yandexbot
ua: "YandexBot"
domains:
  - "yandex.com"
  - "yandex.ru"
rdns: true
```

### Common Mistakes

| Mistake | Problem | Solution |
|---------|---------|----------|
| Wrong casing | "googlebot" won't match "Googlebot/2.1" | Use exact casing: "Googlebot" |
| Wrong parser | JSON not parsed correctly | Match parser to JSON structure |
| Missing `rdns: true` | RDNS verification not performed | Add `rdns: true` for DNS-based bots |
| Empty `custom: []` | Unnecessary configuration | Omit empty fields |

### Testing New Bot Config

```bash
# Run tests to verify bot parsing
go test -v ./...

# Run specific parser test
go test -v -run TestGoogleParser ./parser/

# Validate IP list format
curl -s https://example.com/bot-ips.json | jq '.prefixes[0]'
```

## Contributing

Contributions are welcome! Whether you want to add new bots, fix bugs, or improve documentation.

### Ways to Contribute

1. **Add new bot configurations** - Custom definitions live in `<root>/conf.d/`; built-in additions belong in the source of truth [`cnlangzi/knownbots-rust`](https://github.com/cnlangzi/knownbots-rust)
2. **Fix parser issues** - Handle new or different IP list formats
3. **Improve documentation** - Fix typos, clarify instructions, add examples
4. **Report bugs** - Open issues with minimal reproduction steps
5. **Suggest features** - Open discussions about new functionality

### Submitting Pull Requests

1. **Fork the repository** on GitHub
2. **Create a feature branch**: `git checkout -b add-newbot`
3. **Add your bot configuration** to `<root>/conf.d/newbot.yaml` (built-in additions are synced from the source of truth with `make bots-sync`)
4. **Test your changes**:
   ```bash
   go test -short ./...
   go test -v -run TestNewBot ./parser/
   ```
5. **Commit using Google Git convention**:
   ```bash
   git commit -m "feat: add NewBot configuration

   - Add NewBot YAML configuration
   - Verify User-Agent matching
   - Test IP parsing with official API

   PiperOrigin-RevId: XXXXXXXX
   Change-Id: IXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX
   ```
6. **Push and create a Pull Request**

### Bot Configuration Guidelines

When adding a new bot configuration:

1. **Verify the User-Agent** from official documentation
   - Use exact casing (e.g., "Googlebot", not "googlebot")
   - Check for word boundary matching requirements

2. **Find the official IP list URL**
   - Most major bots publish JSON/TXT IP lists
   - Prefer official sources over third-party aggregators

3. **Choose the correct parser**
   - Match the parser to the actual JSON structure
   - Test with real API response before submitting

4. **Test thoroughly**
   - Run `go test -short ./...` to verify no regressions
   - Check integration tests pass for new bot if applicable

### Code Style

- Follow [standard Go conventions](https://go.dev/doc/effective_go)
- Run `go fmt ./...` before committing
- Run `go vet ./...` to catch potential issues
- Add tests for new functionality

## License

[MIT License](LICENSE)

## Author

**Dayi Chen** - [GitHub](https://github.com/cnlangzi)

## Acknowledgments

- Inspired by Google's official [bot verification documentation](https://developers.google.com/search/docs/crawling-indexing/verifying-googlebot)
- Performance patterns influenced by Go stdlib's `sync/atomic` and `net/netip` designs
- Special thanks to all contributors and users providing feedback

---

**⭐ Star this project if you find it useful!**

**📝 Questions?** Open an issue or start a discussion!

**🐛 Found a bug?** Please report it with minimal reproduction steps!
