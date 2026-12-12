package importer

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const archiveURL = "https://ftp.ncbi.nlm.nih.gov/pub/taxonomy/taxdump.tar.gz"
const maxCompressed = 2 << 30

var ErrDownload = errors.New("NCBI download failed")

func downloadClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func fetch(ctx context.Context, client *http.Client, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "TaxoGo/1")
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDownload, err)
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%w: HTTP %d", ErrDownload, res.StatusCode)
	}
	return res.Body, nil
}

// NCBI supplies MD5 for transfer checking. Snapshot identity always uses SHA-256.
func checksum(ctx context.Context, client *http.Client) (string, error) {
	body, err := fetch(ctx, client, archiveURL+".md5")
	if err != nil {
		return "", err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, 1025))
	parts := strings.Fields(string(data))
	if err != nil || len(data) > 1024 || len(parts) != 2 || strings.TrimPrefix(parts[1], "*") != "taxdump.tar.gz" {
		return "", fmt.Errorf("%w: invalid checksum response", ErrDownload)
	}
	decoded, err := hex.DecodeString(parts[0])
	if err != nil || len(decoded) != md5.Size {
		return "", fmt.Errorf("%w: invalid checksum", ErrDownload)
	}
	return strings.ToLower(parts[0]), nil
}

func stageSource(ctx context.Context, client *http.Client, source string, dst io.Writer) (string, error) {
	var in io.ReadCloser
	var expected string
	var err error
	if source == "" {
		expected, err = checksum(ctx, client)
		if err != nil {
			return "", err
		}
		in, err = fetch(ctx, client, archiveURL)
	} else {
		in, err = os.Open(source)
	}
	if err != nil {
		return "", err
	}
	defer in.Close()
	hash := sha256.New()
	writer := io.MultiWriter(dst, hash)
	var reader io.Reader = cancellable{ctx, in}
	check := md5.New()
	if expected != "" {
		writer = io.MultiWriter(writer, check)
		reader = downloadReader{reader}
	}
	n, err := io.Copy(writer, io.LimitReader(reader, maxCompressed+1))
	if err != nil {
		return "", err
	}
	if n > maxCompressed {
		return "", invalid("compressed archive exceeds 2 GiB")
	}
	if expected != "" && hex.EncodeToString(check.Sum(nil)) != expected {
		return "", fmt.Errorf("%w: checksum mismatch", ErrDownload)
	}
	return fmt.Sprintf("sha256:%x", hash.Sum(nil)), nil
}

// Keep local staging failures distinct from remote read failures.
type downloadReader struct{ io.Reader }

func (r downloadReader) Read(buf []byte) (int, error) {
	n, err := r.Reader.Read(buf)
	if err != nil && err != io.EOF {
		return n, fmt.Errorf("%w: %v", ErrDownload, err)
	}
	return n, err
}
