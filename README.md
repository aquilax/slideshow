# Slideshow

Small slideshow server for a directory of images.

## Usage

```bash
go run main.go [options] <image_dir>
```

Open `http://localhost:8080` by default. Click or press Space, Right Arrow, or `j` to advance. Press Left Arrow or `k` to go back.

## Options

- `-address` - Address and port to listen on (default `0.0.0.0:8080`)
- `-interval` - Seconds per image (default `5`)
- `-shuffle` - Shuffle images (disabled by default)
- `-noloop` - Stop at the final image instead of looping (disabled by default)

Example:

```bash
go run main.go -address 127.0.0.1:8081 -interval 10 -shuffle /path/to/images
```

Send `SIGHUP` to the running process to reindex the image directory:

```bash
kill -HUP <pid>
```
