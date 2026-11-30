package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
)

type Reservation struct {
	Cron  string   `json:"cron"`
	Name  string   `json:"name,omitempty"`
	Feeds []string `json:"feeds,omitempty"`
}

type Feed struct {
	Title string `json:"title,omitempty"`
}

type Config struct {
	Stations map[string][]Reservation `json:"stations"`
	Feeds    map[string]Feed          `json:"feeds,omitempty"`
}

func LoadConfig(path string) (Config, error) {
	f, err := os.Open(path)

	if err != nil {
		return Config{}, err
	}

	defer f.Close()

	var c Config
	if err := json.NewDecoder(f).Decode(&c); err != nil {
		return Config{}, err
	}

	if c.Stations == nil {
		return Config{}, errors.New("config: stations is required")
	}

	return c, nil
}

func SetupConfig(ctx context.Context) error {

	r := &Radiko{}
	stations, err := r.StationList(ctx)
	if err != nil {
		return err
	}

	c := Config{Stations: map[string][]Reservation{}}

	for _, station := range stations {
		c.Stations[station] = []Reservation{}
	}

	byt, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}

	if _, err := io.Copy(os.Stdout, bytes.NewReader(byt)); err != nil {
		return err
	}

	return nil
}
