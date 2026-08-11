// release-archive creates a reproducible gzip-compressed tar archive containing
// one troupe executable. It is intentionally dependency-free for release hosts.
package main

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"time"
)

func main() {
	if len(os.Args) != 4 {
		log.Fatalf("usage: %s <binary> <archive> <source-date-epoch>", os.Args[0])
	}
	mtime, err := strconv.ParseInt(os.Args[3], 10, 64)
	if err != nil {
		log.Fatalf("invalid source-date-epoch: %v", err)
	}

	binary, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer binary.Close()
	info, err := binary.Stat()
	if err != nil {
		log.Fatal(err)
	}

	archive, err := os.Create(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	gzipWriter := gzip.NewWriter(archive)
	gzipWriter.Name = ""
	gzipWriter.Comment = ""
	gzipWriter.ModTime = time.Unix(mtime, 0).UTC()
	gzipWriter.OS = 255
	tarWriter := tar.NewWriter(gzipWriter)
	header := &tar.Header{
		Name:       "troupe",
		Mode:       0o755,
		Size:       info.Size(),
		ModTime:    time.Unix(mtime, 0).UTC(),
		AccessTime: time.Time{},
		ChangeTime: time.Time{},
		Uid:        0,
		Gid:        0,
		Format:     tar.FormatUSTAR,
	}
	if err := tarWriter.WriteHeader(header); err != nil {
		log.Fatal(err)
	}
	if _, err := io.Copy(tarWriter, binary); err != nil {
		log.Fatal(err)
	}
	if err := tarWriter.Close(); err != nil {
		log.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		log.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		log.Fatal(err)
	}
	if err := os.Chmod(os.Args[2], 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println(os.Args[2])
}
