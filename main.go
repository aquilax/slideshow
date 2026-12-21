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
	shuffle bool
	noloop  bool
}

func (s *Slideshow) Next(current string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	total := len(s.images)
	if total == 0 {
		return ""
	}

	index := -1
	for i, image := range s.images {
		if image == current {
			index = i
			break
		}
	}

	if index == -1 {
		return s.images[0]
	}
	if index == total-1 {
		if s.noloop {
			return s.images[index]
		}
		if s.shuffle {
			rand.Shuffle(total, func(i, j int) {
				s.images[i], s.images[j] = s.images[j], s.images[i]
			})
		}
		return s.images[0]
	}
	return s.images[index+1]
}

func (s *Slideshow) Previous(current string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	total := len(s.images)
	if total == 0 {
		return ""
	}

	index := -1
	for i, image := range s.images {
		if image == current {
			index = i
			break
		}
	}

	if index <= 0 {
		if s.noloop || index == -1 {
			return s.images[0]
		}
		return s.images[total-1]
	}
	return s.images[index-1]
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
  let currentPath = '';
  let nextItem = null;
  let timer = null;
  let navigationId = 0;

  function encodePath(p) {
    return p.split('/').map(encodeURIComponent).join('/');
  }

  async function fetchPath(direction, fromPath) {
    const query = new URLSearchParams({ current: fromPath });
    const res = await fetch('/api/' + direction + '?' + query);
    return await res.json();
  }

  async function preloadNext(id) {
    const item = await fetchPath('next', currentPath);
    if (id !== navigationId) return;
    nextItem = item;
    const preload = new Image();
    preload.src = '/img/' + encodePath(item.path);
  }

  function display(item) {
    currentPath = item.path;
    nextItem = null;
    img.src = '/img/' + encodePath(item.path);
    cap.textContent = item.path;
  }

  async function showNext(id) {
    const item = nextItem || await fetchPath('next', currentPath);
    if (id !== navigationId) return;
    display(item);
    preloadNext(id);
  }

  async function showPrevious(id) {
    const item = await fetchPath('previous', currentPath);
    if (id !== navigationId) return;
    display(item);
    preloadNext(id);
  }

  function navigate(direction) {
    clearInterval(timer);
    const id = ++navigationId;
    if (direction === 'previous') {
      showPrevious(id);
    } else {
      showNext(id);
    }
    timer = setInterval(() => {
      const intervalNavigationId = ++navigationId;
      showNext(intervalNavigationId);
    }, intervalMs);
  }

  navigate('next');

  document.body.addEventListener('click', () => navigate('next'));
  document.addEventListener('keydown', (e) => {
    const key = e.key.toLowerCase();
    if (e.code === 'Space' || e.key === ' ') {
      e.preventDefault();
      navigate('next');
    } else if (e.key === 'ArrowLeft' || key === 'k') {
      e.preventDefault();
      navigate('previous');
    } else if (e.key === 'ArrowRight' || key === 'j') {
      e.preventDefault();
      navigate('next');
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

	mux.HandleFunc("GET /api/next", func(w http.ResponseWriter, r *http.Request) {
		path := show.Next(r.URL.Query().Get("current"))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"path": path})
	})

	mux.HandleFunc("GET /api/previous", func(w http.ResponseWriter, r *http.Request) {
		path := show.Previous(r.URL.Query().Get("current"))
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
