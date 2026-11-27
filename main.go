package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const (
	apiURL      = "https://otapp.co.tz/api/movie/getMovies"
	ntfyServer  = "https://ntfy.sh"
	ntfyTopic   = "doom-is-cooking-6f4b7326"
	attachURL   = "https://raw.githubusercontent.com/tacheraSasi/doomsday-watch/main/assets/doomsday.jpg"
	clickURL    = "https://otapp.co.tz/movie"
	stateFile   = "state.json"
	matchPhrase = "avengers doomsday"

	pollInterval     = 5 * time.Minute
	httpTimeout      = 30 * time.Second
	maxResponseBytes = 8 << 20
)

// Config holds everything the watcher needs. Environment variables win over
// defaults; a local .env file is loaded first for convenience.
type Config struct {
	APIURL      string
	NtfyServer  string
	NtfyTopic   string
	NtfyToken   string
	AttachURL   string
	ClickURL    string
	Phrases     []string
	Interval    time.Duration
	StateFile   string
	HTTPTimeout time.Duration
}

// Movie is the subset of the catalog response we use.
type Movie struct {
	ID        string `json:"movie_id"`
	Name      string `json:"movie_name"`
	Languages string `json:"movie_languages"`
	Runtime   string `json:"movie_run_time"`
	Genre     string `json:"movie_genre"`
	Rating    string `json:"movie_restriction"`
}

type apiResponse struct {
	Status  int     `json:"status"`
	Message string  `json:"message"`
	Movies  []Movie `json:"movies_list"`
}

type watcherState struct {
	Notified      bool       `json:"notified"`
	MatchedName   string     `json:"matched_name,omitempty"`
	NotifiedAt    *time.Time `json:"notified_at,omitempty"`
	LastCheckedAt *time.Time `json:"last_checked_at,omitempty"`
}

// App is the poller and notifier.
type App struct {
	cfg    Config
	client *http.Client
	now    func() time.Time
}

func NewApp(cfg Config) *App {
	return &App{
		cfg: cfg,
		client: &http.Client{
			Timeout: cfg.HTTPTimeout,
		},
		now: time.Now,
	}
}

func main() {
	log.SetFlags(log.LstdFlags)

	once := flag.Bool("once", false, "run a single check and exit")
	test := flag.Bool("test", false, "send a test notification with the image and exit")
	flag.Parse()

	cfg := DefaultConfig()
	app := NewApp(cfg)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *test {
		if err := app.SendTest(ctx); err != nil {
			log.Fatalf("test notification failed: %v", err)
		}
		log.Printf("test notification sent to %s/%s", cfg.NtfyServer, cfg.NtfyTopic)
		return
	}

	if *once {
		if err := app.CheckOnce(ctx); err != nil {
			log.Fatalf("check failed: %v", err)
		}
		return
	}

	log.Printf("watching %q every %s (topic: %s)", strings.Join(cfg.Phrases, ", "), cfg.Interval, cfg.NtfyTopic)
	if err := app.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("watcher stopped: %v", err)
	}
}

// DefaultConfig is the hardcoded configuration for this watcher.
func DefaultConfig() Config {
	return Config{
		APIURL:      apiURL,
		NtfyServer:  ntfyServer,
		NtfyTopic:   ntfyTopic,
		AttachURL:   attachURL,
		ClickURL:    clickURL,
		Phrases:     []string{matchPhrase},
		Interval:    pollInterval,
		StateFile:   stateFile,
		HTTPTimeout: httpTimeout,
	}
}

// Run polls immediately and then on the configured interval until ctx ends.
func (a *App) Run(ctx context.Context) error {
	if err := a.CheckOnce(ctx); err != nil {
		log.Printf("initial check failed: %v", err)
	}

	ticker := time.NewTicker(a.cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := a.CheckOnce(ctx); err != nil {
				log.Printf("check failed: %v", err)
			}
		}
	}
}

// CheckOnce fetches the catalog and notifies at most once when a watched title
// appears.
func (a *App) CheckOnce(ctx context.Context) error {
	start := time.Now()
	resp, err := a.fetchCatalog(ctx)
	if err != nil {
		return err
	}

	state := a.loadState()
	now := a.now()
	state.LastCheckedAt = &now

	movie, matched := findMatch(resp.Movies, a.cfg.Phrases)
	switch {
	case matched && !state.Notified:
		if err := a.notifyMovie(ctx, movie); err != nil {
			// Keep Notified false so the next poll retries the notification.
			_ = a.saveState(state)
			return fmt.Errorf("notify: %w", err)
		}
		state.Notified = true
		state.MatchedName = movie.Name
		state.NotifiedAt = &now
		log.Printf("MATCH: %q is online. Notification sent.", movie.Name)
	case matched:
		log.Printf("match present (%q), already notified at %s", movie.Name, formatTime(state.NotifiedAt))
	default:
		log.Printf("not uploaded yet (%d movies checked, %s)", len(resp.Movies), time.Since(start).Round(time.Millisecond))
	}

	if err := a.saveState(state); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	return nil
}

func (a *App) fetchCatalog(ctx context.Context) (*apiResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.APIURL, strings.NewReader("{}"))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", "https://otapp.co.tz")
	req.Header.Set("Referer", "https://otapp.co.tz/movie")
	req.Header.Set("User-Agent", "doomsday-watch/1.0 (+https://github.com/tacheraSasi)")

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request catalog: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read catalog: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catalog returned HTTP %d: %s", resp.StatusCode, snippet(body))
	}

	var out apiResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("decode catalog: %w", err)
	}
	if out.Status != 0 && out.Status != http.StatusOK {
		return nil, fmt.Errorf("catalog status %d: %s", out.Status, out.Message)
	}
	return &out, nil
}

// notifyMovie sends the high-priority push with the hosted image attached.
func (a *App) notifyMovie(ctx context.Context, movie Movie) error {
	title := fmt.Sprintf("%s is on OTAPP", movie.Name)
	message := fmt.Sprintf(
		"%s is now available on OTAPP.\n\nLanguage: %s\nRuntime: %s\nGenre: %s\nRating: %s\n\nOpen OTAPP: %s",
		movie.Name,
		orUnknown(movie.Languages),
		orUnknown(movie.Runtime),
		orUnknown(movie.Genre),
		orUnknown(movie.Rating),
		a.cfg.ClickURL,
	)
	return a.send(ctx, title, message)
}

// SendTest sends a test push so delivery, priority and the image can be
// verified without waiting for the movie.
func (a *App) SendTest(ctx context.Context) error {
	title := "Doomsday watcher test"
	message := "The Avengers: Doomsday watcher is running. This is the image it will attach when the movie appears on OTAPP."
	return a.send(ctx, title, message)
}

func (a *App) send(ctx context.Context, title, message string) error {
	if strings.TrimSpace(a.cfg.NtfyTopic) == "" {
		return errors.New("NTFY_TOPIC is empty")
	}

	endpoint := a.cfg.NtfyServer + "/" + url.PathEscape(a.cfg.NtfyTopic)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(message))
	if err != nil {
		return err
	}
	req.Header.Set("Title", title)
	req.Header.Set("Priority", "high")
	req.Header.Set("Tags", "movie,popcorn,rotating_light")
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	req.Header.Set("Click", a.cfg.ClickURL)
	if a.cfg.AttachURL != "" {
		req.Header.Set("Attach", a.cfg.AttachURL)
	}
	if a.cfg.NtfyToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.cfg.NtfyToken)
	}

	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("post notification: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("ntfy returned HTTP %d: %s", resp.StatusCode, snippet(body))
	}
	log.Printf("notification accepted by ntfy (%s)", snippet(body))
	return nil
}

// findMatch returns the first movie whose normalized name contains a watched
// phrase. Normalization ignores case and punctuation, so "Avengers: Doomsday"
// matches "avengers doomsday".
func findMatch(movies []Movie, phrases []string) (Movie, bool) {
	for _, movie := range movies {
		name := padded(normalize(movie.Name))
		for _, phrase := range phrases {
			p := normalize(phrase)
			if p == "" {
				continue
			}
			if strings.Contains(name, " "+p+" ") {
				return movie, true
			}
		}
	}
	return Movie{}, false
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func normalize(s string) string {
	return strings.TrimSpace(nonAlnum.ReplaceAllString(strings.ToLower(s), " "))
}

func padded(s string) string {
	return " " + s + " "
}

func (a *App) loadState() watcherState {
	var st watcherState
	b, err := os.ReadFile(a.cfg.StateFile)
	if err != nil {
		return st
	}
	if err := json.Unmarshal(b, &st); err != nil {
		log.Printf("ignoring unreadable state file %s: %v", a.cfg.StateFile, err)
		return watcherState{}
	}
	return st
}

func (a *App) saveState(st watcherState) error {
	if a.cfg.StateFile == "" {
		return nil
	}
	dir := filepath.Dir(a.cfg.StateFile)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.cfg.StateFile + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.cfg.StateFile)
}

func orUnknown(s string) string {
	if s = strings.TrimSpace(s); s == "" {
		return "unknown"
	}
	return s
}

func formatTime(t *time.Time) string {
	if t == nil {
		return "never"
	}
	return t.Format(time.RFC3339)
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}
