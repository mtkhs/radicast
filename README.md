# フォーク版の変更点など

* forked from [soh335/radicast](https://github.com/soh335/radicast)
* こちらを参考に変更点を取り込み：https://omiso46.blogspot.com/2018/05/raspberrypi-radiko-podcast_23.html
* Docker イメージを Alpine 化 (x86_64)
* partial key の取得方法の変更に伴う修正 from [kojisano/radicast](https://github.com/kojisano/radicast)
* rtmpdump と Flash の対応を削除して HLS 配信の録音に対応
* 旧配信 URL の廃止に対応（ストリーム URL を API から動的取得）
* [Docker Hub](https://hub.docker.com/r/mtkhs/radicast/)

# radicast

* record radiko
* serve rss for podcast

## REQUIRE

* ffmpeg
* or docker (see docker section)

## INSTALL

```
$ go get github.com/mtkhs/radicast
```

## USAGE

### SETUP CONFIG.JSON

```
$ radicast --setup > config.json
```

### EDIT CONFIG.JSON

```
$ vim config.json
$ cat config.json

{
  "stations": {
    "FMT": [
      {"cron": "0 0 17 * * *", "name": "my program", "feeds": ["junk"]}
    ]
  },
  "feeds": {
    "junk": {"title": "JUNK"}
  }
}
```

* `name` is a memo and can be omitted
* `feeds` of a reservation (tags) makes the recording also served at `/rss/{feed}`
* `feeds` at the top level is optional: `title` is the channel name of `/rss/{feed}` (default: `radicast - {feed}`)
* the cover of `/rss/{feed}` is the program image of its latest recording

cron specification is [here](https://godoc.org/github.com/robfig/cron#hdr-CRON_Expression_Format)

### LAUNCH

```
$ radicast
$ curl 127.0.0.1:3355/ # links to the feeds
$ curl 127.0.0.1:3355/rss # podcast rss
$ curl 127.0.0.1:3355/rss/junk # podcast rss of the feed "junk"
```

### TAG EXISTING RECORDINGS

```
$ radicast --tag-recordings
```

* write feeds.json to recordings without it, from the reservations in config.json, then exit

### RELOAD CONFIG.JSON

* reload config when receive HUP signal

## DOCKER

```
$ mkdir workspace
$ cd workspace
$ docker pull mtkhs/radicast
$ docker run --rm mtkhs/radicast:latest --setup > config.json
$ docker run --rm -p 3355:3355 -v `pwd`:/workspace mtkhs/radicast:latest --config /workspace/config.json --output /workspace/output
```

* [docker-hub](https://hub.docker.com/r/mtkhs/radicast/)

## SEE ALSO

* [ripdiko](https://github.com/miyagawa/ripdiko)
* [rec_radiko.sh](https://gist.github.com/matchy2/3956266)

## LICENSE

* MIT
