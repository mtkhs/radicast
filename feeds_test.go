package main

import (
	"io/ioutil"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeRecording(t *testing.T, output string, station string, ft string, to string, feeds []string) string {
	dir := filepath.Join(output, ft+"_"+station)
	if err := os.MkdirAll(dir, 0777); err != nil {
		t.Fatal(err)
	}
	xml := `<prog id="1" ft="` + ft + `" to="` + to + `"><title>t` + ft + `</title><img>a.png</img></prog>`
	if err := ioutil.WriteFile(filepath.Join(dir, "podcast.xml"), []byte(xml), 0666); err != nil {
		t.Fatal(err)
	}
	if err := ioutil.WriteFile(filepath.Join(dir, "podcast.m4a"), []byte("m4a"), 0666); err != nil {
		t.Fatal(err)
	}
	if feeds != nil {
		if err := WriteFeeds(dir, feeds); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func writeConfig(t *testing.T, src string) string {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := ioutil.WriteFile(path, []byte(src), 0666); err != nil {
		t.Fatal(err)
	}
	return path
}

func Test__load_config(t *testing.T) {
	src := `{"stations": {"TBS": [{"cron": "0 0 1 * * 2", "name": "junk", "feeds": ["junk"]}, {"cron": "0 0 17 * * *"}], "FMT": []}, "feeds": {"junk": {"title": "JUNK"}}}`
	c, err := LoadConfig(writeConfig(t, src))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Stations: map[string][]Reservation{
			"TBS": {{Name: "junk", Cron: "0 0 1 * * 2", Feeds: []string{"junk"}}, {Cron: "0 0 17 * * *"}},
			"FMT": {},
		},
		Feeds: map[string]Feed{"junk": {Title: "JUNK"}},
	}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("got %v want %v", c, want)
	}
}

func Test__load_config_requires_stations(t *testing.T) {
	for _, src := range []string{`{"TBS": [{"cron": "0 0 1 * * *"}]}`, `{"feeds": {}}`, `{"stations": {"TBS": ["0 0 1 * * *"]}}`} {
		if _, err := LoadConfig(writeConfig(t, src)); err == nil {
			t.Errorf("%s should be rejected", src)
		}
	}
}

func Test__match_feeds_boundary(t *testing.T) {
	config := Config{Stations: map[string][]Reservation{
		"TBS": {
			{Cron: "0 0 1 * * *", Feeds: []string{"a", "b"}},
			{Cron: "0 30 1 * * *", Feeds: []string{"b", "c"}},
			{Cron: "0 0 2 * * *", Feeds: []string{"end"}},
		},
		"FMT": {{Cron: "0 0 1 * * *", Feeds: []string{"other"}}},
	}}
	prog := &RadikoProg{Ft: "20240101010000", To: "20240101020000"}
	got, err := MatchFeeds(config, "TBS", prog)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func Test__tag_recordings(t *testing.T) {
	output, err := ioutil.TempDir("", "radicast")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(output)

	config := Config{Stations: map[string][]Reservation{"TBS": {{Cron: "0 0 1 * * *", Feeds: []string{"junk"}}}}}
	hit := writeRecording(t, output, "TBS", "20240101010000", "20240101020000", nil)
	miss := writeRecording(t, output, "TBS", "20240101020000", "20240101030000", nil)
	other := writeRecording(t, output, "FMT", "20240101010000", "20240101020000", nil)
	tagged := writeRecording(t, output, "TBS", "20240102010000", "20240102020000", []string{"keep"})

	n, err := TagRecordings(config, output)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("tagged %d want 1", n)
	}
	if feeds, err := ReadFeeds(hit); err != nil || !reflect.DeepEqual(feeds, []string{"junk"}) {
		t.Errorf("hit: %v %v", feeds, err)
	}
	for _, dir := range []string{miss, other} {
		if _, err := os.Stat(filepath.Join(dir, "feeds.json")); err == nil {
			t.Errorf("%s should not be tagged", dir)
		}
	}
	if feeds, _ := ReadFeeds(tagged); !reflect.DeepEqual(feeds, []string{"keep"}) {
		t.Errorf("existing feeds changed: %v", feeds)
	}
}

func Test__rss_by_feed(t *testing.T) {
	output, err := ioutil.TempDir("", "radicast")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(output)

	writeRecording(t, output, "TBS", "20240101010000", "20240101020000", []string{"junk", "owarai"})
	writeRecording(t, output, "TBS", "20240102010000", "20240102020000", []string{"owarai"})
	writeRecording(t, output, "TBS", "20240103010000", "20240103020000", nil)

	s := &Server{Output: output, Title: "radicast", FeedTitle: func(feed string) string {
		return map[string]string{"junk": "JUNK"}[feed]
	}}
	baseUrl, _ := url.Parse("http://localhost")

	for feed, want := range map[string]int{"": 3, "junk": 1, "owarai": 2, "none": 0} {
		rss, err := s.rss(baseUrl, feed)
		if err != nil {
			t.Fatal(err)
		}
		if len(rss.Channel.Items) != want {
			t.Errorf("feed %q: %d items want %d", feed, len(rss.Channel.Items), want)
		}
		title := "radicast"
		if feed != "" {
			title += " - " + feed
		}
		if feed == "junk" {
			title = "JUNK"
		}
		if rss.Channel.Title != title {
			t.Errorf("feed %q: title %q", feed, rss.Channel.Title)
		}
	}
}

func Test__rss_cover(t *testing.T) {
	output := t.TempDir()
	writeRecording(t, output, "TBS", "20240101010000", "20240101020000", []string{"junk"})
	writeRecording(t, output, "TBS", "20240102010000", "20240102020000", []string{"junk"})

	s := &Server{Output: output, Title: "radicast"}
	baseUrl, _ := url.Parse("http://localhost")

	for feed, want := range map[string]string{
		"":     "http://localhost/radicast.png",
		"junk": "http://localhost/podcast/20240102010000_TBS.png",
		"none": "http://localhost/radicast.png",
	} {
		rss, err := s.rss(baseUrl, feed)
		if err != nil {
			t.Fatal(err)
		}
		if got := rss.Channel.ITunesImage.Href; got != want {
			t.Errorf("feed %q: cover %q want %q", feed, got, want)
		}
	}
}

func Test__index(t *testing.T) {
	output := t.TempDir()
	writeRecording(t, output, "TBS", "20240101010000", "20240101020000", []string{"junk", "owarai"})
	writeRecording(t, output, "TBS", "20240102010000", "20240102020000", []string{"owarai"})
	writeRecording(t, output, "TBS", "20240103010000", "20240103020000", nil)

	s := &Server{Output: output, Title: "radicast", FeedTitle: func(feed string) string {
		return map[string]string{"junk": "JUNK"}[feed]
	}}
	w := httptest.NewRecorder()
	if err := s.index(w, httptest.NewRequest("GET", "/", nil)); err != nil {
		t.Fatal(err)
	}
	want := `<a href="/rss">all</a><br>
<a href="/rss/junk">JUNK</a><br>
<a href="/rss/owarai">radicast - owarai</a><br>
`
	if got := w.Body.String(); got != want {
		t.Errorf("got %q want %q", got, want)
	}
}
