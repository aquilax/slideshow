package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

var validExts = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".gif":  true,
	".webp": true,
	".bmp":  true,
}

type Slideshow struct {
	mu      sync.Mutex
	images  []string
	index   int
	shuffle bool
	noloop  bool
}

func (s *Slideshow) Next() (string, int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	total := len(s.images)
	if total == 0 {
		return "", 0, 0
	}
	choice := s.images[s.index]
	currentNum := s.index + 1
	if s.noloop && s.index == total-1 {
		return choice, currentNum, total
	}
	s.index++
	if s.index >= total {
		if s.shuffle {
			rand.Shuffle(total, func(i, j int) {
				s.images[i], s.images[j] = s.images[j], s.images[i]
			})
		}
		s.index = 0
	}
	return choice, currentNum, total
}

func (s *Slideshow) Reload(root string) error {
	log.Printf("Recursively scanning %s...", root)
	images, err := scanImages(root)
	if err != nil {
		return err
	}
	if s.shuffle {
		rand.Shuffle(len(images), func(i, j int) {
			images[i], images[j] = images[j], images[i]
		})
	}

	s.mu.Lock()
	s.images = images
	s.index = 0
	s.mu.Unlock()

	if s.shuffle {
		log.Printf("Indexed and shuffled %d images.", len(images))
	} else {
		log.Printf("Indexed %d images.", len(images))
	}
	return nil
}

func scanImages(root string) ([]string, error) {
	var images []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if validExts[ext] {
			rel, err := filepath.Rel(root, path)
			if err == nil {
				images = append(images, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	return images, err
}

func main() {
	address := flag.String("address", "0.0.0.0:8080", "Address and port to listen on")
	interval := flag.Int("interval", 5, "Seconds per image")
	shuffle := flag.Bool("shuffle", false, "Shuffle images")
	noloop := flag.Bool("noloop", false, "Disable looping")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options] <image_dir>\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() < 1 {
		flag.Usage()
		os.Exit(1)
	}

	imageDir, err := filepath.Abs(flag.Arg(0))
	if err != nil {
		log.Fatalf("Invalid path: %v", err)
	}
	info, err := os.Stat(imageDir)
	if err != nil || !info.IsDir() {
		log.Fatalf("Error: '%s' is not a valid directory", imageDir)
	}

	show := &Slideshow{shuffle: *shuffle, noloop: *noloop}
	if err := show.Reload(imageDir); err != nil {
		log.Fatalf("Initial scan failed: %v", err)
	}

	// Listen for SIGHUP to reindex and reshuffle on the fly
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGHUP)
	go func() {
		for range sigChan {
			log.Println("Received SIGHUP: reindexing library...")
			if err := show.Reload(imageDir); err != nil {
				log.Printf("Reindex failed: %v", err)
			}
		}
	}()

	intervalMs := *interval * 1000

	htmlPage := fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>Slideshow</title>
<style>
  html, body {
    margin: 0; padding: 0; width: 100vw; height: 100vh;
    background: #000; overflow: hidden;
    display: flex; align-items: center; justify-content: center;
    cursor: none;
  }
  img {
    width: 100vw; height: 100vh;
    object-fit: contain;
    image-rendering: pixelated;
    image-rendering: crisp-edges;
  }
  #caption {
    position: fixed; bottom: 14px; right: 18px;
    color: rgba(255, 255, 255, 0.45);
    font-family: monospace; font-size: 13px;
    background: rgba(0, 0, 0, 0.55);
    padding: 4px 8px; border-radius: 4px;
    pointer-events: none;
  }
</style>
</head>
<body>
  <img id="display" src="" alt="">
  <div id="caption"></div>
<script>
  const img = document.getElementById('display');
  const cap = document.getElementById('caption');
  const intervalMs = %d;
  let nextItem = null;
  let timer = null;

  function encodePath(p) {
    return p.split('/').map(encodeURIComponent).join('/');
  }

  async function fetchNext() {
    const res = await fetch('/api/random');
    nextItem = await res.json();
    const preload = new Image();
    preload.src = '/img/' + encodePath(nextItem.path);
  }

  async function showNext() {
    if (!nextItem) await fetchNext();
    const current = nextItem;
    nextItem = null;
    img.src = '/img/' + encodePath(current.path);
    cap.textContent = current.path;
    fetchNext();
  }

  function advanceAndReset() {
    clearInterval(timer);
    showNext();
    timer = setInterval(showNext, intervalMs);
  }

  advanceAndReset();

  document.body.addEventListener('click', advanceAndReset);
  document.addEventListener('keydown', (e) => {
    if (e.code === 'Space' || e.key === ' ') {
      e.preventDefault();
      advanceAndReset();
    }
  });
</script>
</body>
</html>`, intervalMs)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(htmlPage))
	})

	mux.HandleFunc("GET /api/random", func(w http.ResponseWriter, r *http.Request) {
		path, _, _ := show.Next()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]string{"path": path})
	})

	fileServer := http.StripPrefix("/img/", http.FileServer(http.Dir(imageDir)))
	mux.HandleFunc("GET /img/", func(w http.ResponseWriter, r *http.Request) {
		relPath := strings.TrimPrefix(r.URL.Path, "/img/")
		log.Printf("Serving image: %s", relPath)
		fileServer.ServeHTTP(w, r)
	})

	addr := *address
	log.Printf("Serving on http://%s (PID %d — send SIGHUP to reindex)", addr, os.Getpid())
	log.Fatal(http.ListenAndServe(addr, mux))
}
