package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io/ioutil"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron"
)

type Radicast struct {
	reloadChan chan struct{}
	saveChan   chan *Radiko
	configPath string
	cron       *cron.Cron
	m          sync.Mutex
	feedsM     sync.RWMutex
	feeds      map[string]Feed
	wg         sync.WaitGroup
	ctx        context.Context
	cancel     context.CancelFunc
	host       string
	port       string
	title      string
	output     string
	bitrate    string
	buffer     int64
	converter  string
}

func NewRadicast(path string, host string, port string, title string, output string, bitrate string, buffer int64, converter string) *Radicast {
	ctx, cancel := context.WithCancel(context.Background())

	r := &Radicast{
		reloadChan: make(chan struct{}),
		saveChan:   make(chan *Radiko),
		configPath: path,
		ctx:        ctx,
		cancel:     cancel,
		host:       host,
		port:       port,
		title:      title,
		output:     output,
		bitrate:    bitrate,
		buffer:     buffer,
		converter:  converter,
	}
	return r
}

func (r *Radicast) Run() error {
	if err := r.ReloadConfig(); err != nil {
		return err
	}

	if _, err := os.Stat(r.output); err != nil {
		if err := os.MkdirAll(r.output, 0777); err != nil {
			return err
		}
	}

	go func() {

		s := &Server{
			Output:    r.output,
			Title:     r.title,
			FeedTitle: r.FeedTitle,
			Addr:      net.JoinHostPort(r.host, r.port),
		}
		if err := s.Run(); err != nil {
			r.Log(err)
			r.Stop()
		}
	}()

	for {
		select {
		case <-r.ctx.Done():
			r.wg.Wait()
			return r.ctx.Err()
		case <-r.reloadChan:
			if err := r.ReloadConfig(); err != nil {
				r.Log(err)
			}
		// if same program is recorded, write files as parallely and may occure error. so write file as serially by channel.
		case radiko := <-r.saveChan:
			func() {
				defer os.RemoveAll(radiko.TempDir)
				if err := radiko.Result.Save(r.output); err != nil {
					r.Log(err)
				}
			}()
		}
	}
}

func (r *Radicast) Stop() {
	r.cancel()
}

func (r *Radicast) FeedTitle(feed string) string {
	r.feedsM.RLock()
	defer r.feedsM.RUnlock()
	return r.feeds[feed].Title
}

func (r *Radicast) ReloadConfig() error {
	r.m.Lock()
	defer r.m.Unlock()

	if r.cron != nil {
		r.cron.Stop()
		r.Log("stop previous cron")
	}

	config, err := LoadConfig(*configPath)
	if err != nil {
		return err
	}

	r.feedsM.Lock()
	r.feeds = config.Feeds
	r.feedsM.Unlock()

	c := cron.New()
	for station, reservations := range config.Stations {
		for _, reservation := range reservations {
			func(station string, spec string, feeds []string) {
				r.Log("station:", station, " spec:", spec)
				c.AddFunc(spec, func() {
					r.wg.Add(1)
					defer r.wg.Done()

					dir, err := ioutil.TempDir("", "radiko")
					if err != nil {
						r.Log(err)
						return
					}

					radiko := &Radiko{
						Station:   station,
						Bitrate:   r.bitrate,
						Buffer:    r.buffer,
						Converter: r.converter,
						TempDir:   dir,
					}

					if err := radiko.Run(r.ctx); err != nil {
						os.RemoveAll(radiko.TempDir)
						r.Log(err)
						return
					}

					radiko.Result.Feeds = feeds

					r.saveChan <- radiko
				})
			}(station, reservation.Cron, reservation.Feeds)
		}
	}
	c.Start()

	r.cron = c

	r.Log("start new cron")

	return nil
}

func (r *Radicast) Log(v ...interface{}) {
	log.Println("[radicast]", fmt.Sprint(v...))
}

func WriteFeeds(dir string, feeds []string) error {
	byt, err := json.Marshal(feeds)
	if err != nil {
		return err
	}
	return ioutil.WriteFile(filepath.Join(dir, "feeds.json"), byt, 0666)
}

func ReadFeeds(dir string) ([]string, error) {
	byt, err := ioutil.ReadFile(filepath.Join(dir, "feeds.json"))
	if err != nil {
		return nil, err
	}
	var feeds []string
	if err := json.Unmarshal(byt, &feeds); err != nil {
		return nil, err
	}
	return feeds, nil
}

func MatchFeeds(config Config, station string, prog *RadikoProg) ([]string, error) {
	ft, err := prog.FtTime()
	if err != nil {
		return nil, err
	}
	to, err := prog.ToTime()
	if err != nil {
		return nil, err
	}
	feeds := []string{}
	for _, reservation := range config.Stations[station] {
		schedule, err := cron.Parse(reservation.Cron)
		if err != nil {
			return nil, err
		}
		if !schedule.Next(ft.Add(-time.Second)).Before(to) {
			continue
		}
		for _, feed := range reservation.Feeds {
			found := false
			for _, f := range feeds {
				found = found || f == feed
			}
			if !found {
				feeds = append(feeds, feed)
			}
		}
	}
	return feeds, nil
}

func TagRecordings(config Config, output string) (int, error) {
	dirs, err := ioutil.ReadDir(output)
	if err != nil {
		return 0, err
	}

	tagged := 0
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		dirPath := filepath.Join(output, dir.Name())
		if _, err := os.Stat(filepath.Join(dirPath, "feeds.json")); err == nil {
			continue
		}
		i := strings.Index(dir.Name(), "_")
		if i < 0 {
			continue
		}
		xmlFile, err := os.Open(filepath.Join(dirPath, "podcast.xml"))
		if err != nil {
			continue
		}
		var prog RadikoProg
		err = xml.NewDecoder(xmlFile).Decode(&prog)
		xmlFile.Close()
		if err != nil {
			continue
		}
		feeds, err := MatchFeeds(config, dir.Name()[i+1:], &prog)
		if err != nil {
			return tagged, err
		}
		if len(feeds) == 0 {
			continue
		}
		if err := WriteFeeds(dirPath, feeds); err != nil {
			return tagged, err
		}
		tagged++
	}
	return tagged, nil
}
